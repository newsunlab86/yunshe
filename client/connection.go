package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"log"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	uuid "github.com/nu7hatch/gouuid"

	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/proxy"
	"github.com/newsunlab86/yunshe/tool"
)

// Status of a Connection
const (
	CONNECTING = iota
	IDLE
	RUNNING
)

// Connection handle a single websocket (HTTP/TCP) connection to an Server
type Connection struct {
	pool   *Pool
	ws     *websocket.Conn
	status int

	wsConnId  string
	wsChannel *websocket.Conn
	wsClient  *websocket.Conn
}

// NewConnection create a Connection object
func NewConnection(pool *Pool) (conn *Connection) {
	conn = new(Connection)
	conn.pool = pool
	conn.status = CONNECTING
	return
}

// Connect to the IsolatorServer using a HTTP websocket
func (connection *Connection) Connect() (err error) {
	log.Printf("Connecting to %s", connection.pool.target)

	// Create a new TCP(/TLS) connection ( no use of net.http )
	connection.ws, _, err = connection.pool.client.dialer.Dial(connection.pool.target, http.Header{"X-SECRET-KEY": {connection.pool.secretKey}})

	if err != nil {
		return err
	}

	log.Printf("Connected to %s", connection.pool.target)

	// Send the greeting message with proxy id and wanted pool size.
	greeting := fmt.Sprintf("%s_%d", connection.pool.client.Config.ID, connection.pool.client.Config.PoolIdleSize)
	err = connection.ws.WriteMessage(websocket.TextMessage, []byte(greeting))
	if err != nil {
		log.Println("greeting error :", err)
		connection.Close()
		return
	}

	go connection.serve()

	return
}

// the main loop it :
//   - wait to receive HTTP requests from the Server
//   - execute HTTP requests
//   - send HTTP response back to the Server
//
// As in the server code there is no buffering of HTTP request/response body
// As is the server if any error occurs the connection is closed/throwed
func (connection *Connection) serve() {
	defer connection.Close()
	r := chi.NewRouter()
	r.Use(common.MiddlewareAuth(common.AuthConfig{Enabled: true, APIKeys: []string{"*"}, AuthPaths: []string{"/ssh", "/email", "/chat"}, TokenHeader: ""}))
	//r.Use(common.MiddlewareCORS(connection.pool.client.ServerConfig.Cors...))

	proxy.ProxyRouter(connection.pool.client.ServerConfig, r)
	tool.ToolRouter(connection.pool.client.ServerConfig, r)

	// Keep connection alive
	go func() {
		for {
			time.Sleep(30 * time.Second)
			err := connection.ws.WriteControl(websocket.PingMessage, []byte{}, time.Now().Add(time.Second))
			if err != nil {
				connection.Close()
			}
		}
	}()

	for {
		// Read request
		connection.status = IDLE
		_, jsonRequest, err := connection.ws.ReadMessage()
		if err != nil {
			log.Println("Unable to read request", err)
			break
		}

		connection.status = RUNNING

		// Trigger a pool refresh to open new connections if needed
		go connection.pool.connector()

		// Deserialize request
		httpRequest := new(common.HTTPRequest)
		err = json.Unmarshal(jsonRequest, httpRequest)
		if err != nil {
			connection.error(fmt.Sprintf("111 Unable to deserialize json http request : %s\n", err))
			break
		}

		req, err := common.UnserializeHTTPRequest(httpRequest)
		if err != nil {
			connection.error(fmt.Sprintf("Unable to deserialize http request : %v\n", err))
			break
		}

		log.Printf("[%s] %s", req.Method, req.URL.Path)

		// Apply blacklist
		if len(connection.pool.client.Config.Blacklist) > 0 {
			for _, rule := range connection.pool.client.Config.Blacklist {
				if rule.Match(req) {
					// Discard request body
					err = connection.discard()
					if err != nil {
						break
					}
					err = connection.error("Destination is forbidden")
					if err != nil {
						break
					}
					continue
				}
			}
		}

		// Apply whitelist
		if len(connection.pool.client.Config.Whitelist) > 0 {
			allowed := false
			for _, rule := range connection.pool.client.Config.Whitelist {
				if rule.Match(req) {
					allowed = true
					break
				}
			}
			if !allowed {
				// Discard request body
				err = connection.discard()
				if err != nil {
					break
				}
				err = connection.error("Destination is not allowed\n")
				if err != nil {
					break
				}
				continue
			}
		}

		// Pipe request body
		_, bodyReader, err := connection.ws.NextReader()
		if err != nil {
			log.Printf("Unable to get response body reader : %v", err)
			break
		}
		req.Body = io.NopCloser(bodyReader)

		var resp *http.Response
		if common.IsWebSocketUpgrade(req) {
			resp = connection.handleWebSocketTunnel(req)
			if resp == nil {
				err = connection.error("Cannot upgrade to backend websocket")
				if err != nil {
					break
				}
				continue
			}
		} else {
			if strings.HasPrefix(req.URL.String(), "nsst://") {
				log.Printf("NSST PROXY: %s", req.URL.String())
				recorder := httptest.NewRecorder()
				r.ServeHTTP(recorder, req)
				resp = recorder.Result()
			} else {
				// Execute request
				resp, err = connection.pool.client.client.Do(req)
				if err != nil {
					err = connection.error(fmt.Sprintf("Unable to execute request : %v\n", err))
					if err != nil {
						break
					}
					continue
				}
			}
		}

		// Serialize response
		jsonResponse, err := json.Marshal(common.SerializeHTTPResponse(resp))
		if err != nil {
			err = connection.error(fmt.Sprintf("Unable to serialize response : %v\n", err))
			if err != nil {
				break
			}
			continue
		}

		// Write response
		err = connection.ws.WriteMessage(websocket.TextMessage, jsonResponse)
		if err != nil {
			log.Printf("Unable to write response : %v", err)
			break
		}

		// Pipe response body
		bodyWriter, err := connection.ws.NextWriter(websocket.BinaryMessage)
		if err != nil {
			log.Printf("Unable to get response body writer : %v", err)
			break
		}
		_, err = io.Copy(bodyWriter, resp.Body)
		if err != nil {
			log.Printf("Unable to get pipe response body : %v", err)
			break
		}
		bodyWriter.Close()
	}
}

func (connection *Connection) handleWebSocketTunnel(req *http.Request) *http.Response {
	newHeader := make(http.Header)
	wsClient, resp, err := websocket.DefaultDialer.Dial(req.URL.String(), newHeader)
	if err != nil {
		connection.error(fmt.Sprintf("Failed to connect to target WebSocket: %v", err))
		return resp
	}
	connection.wsClient = wsClient
	log.Printf("Websocket Connected with status: %s, URL = %s", resp.Status, req.URL.String())

	wsConnID, _ := uuid.NewV4()
	connection.wsConnId = wsConnID.String()
	resp.Header.Add("X-SERVER-WS-ID", wsConnID.String())

	// create websocket channel
	newHeader.Add("X-SERVER-WS-ID", connection.wsConnId)
	newHeader.Add("X-SECRET-KEY", connection.pool.secretKey)
	wsChannel, respChannel, err := websocket.DefaultDialer.Dial(connection.pool.target+"/websocket", newHeader)
	if err != nil {
		connection.error(fmt.Sprintf("Failed to connect to channel WebSocket: %v", err))
		return respChannel
	}
	connection.wsChannel = wsChannel
	log.Printf("Websocket Channel created with status: %s, ID = %s", respChannel.Status, connection.wsConnId)

	go common.TunnelWebsocketMessages(connection.wsClient, connection.wsChannel, connection.wsConnId)
	go common.TunnelWebsocketMessages(connection.wsChannel, connection.wsClient, connection.wsConnId)

	return resp
}

func (connection *Connection) error(msg string) (err error) {
	resp := common.NewHTTPResponse()
	resp.StatusCode = 527
	resp.ContentLength = int64(len(msg))

	// Serialize response
	jsonResponse, err := json.Marshal(resp)
	if err != nil {
		log.Printf("Unable to serialize response : %v", err)
		return
	}

	// Write response
	err = connection.ws.WriteMessage(websocket.TextMessage, jsonResponse)
	if err != nil {
		log.Printf("Unable to write response : %v", err)
		return
	}

	// Write response body
	err = connection.ws.WriteMessage(websocket.BinaryMessage, []byte(msg))
	if err != nil {
		log.Printf("Unable to write response body : %v", err)
		return
	}

	return
}

// Discard request body
func (connection *Connection) discard() (err error) {
	mt, _, err := connection.ws.NextReader()
	if err != nil {
		return nil
	}
	if mt != websocket.BinaryMessage {
		return errors.New("Invalid body message type")
	}
	return
}

// Close close the ws/tcp connection and remove it from the pool
func (connection *Connection) Close() {
	connection.pool.lock.Lock()
	defer connection.pool.lock.Unlock()

	connection.pool.remove(connection)
	// connection.ws.Close()
	if connection.ws != nil { //Fix
		connection.ws.Close()
	}
}
