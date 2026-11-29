package ssh

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"golang.org/x/crypto/ssh"
)

type Proxy struct {
	config *common.ProxySSHConfig
}

func NewProxy(config *common.ProxySSHConfig) *Proxy {
	return &Proxy{config: config}
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

func (p *Proxy) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	toolId := r.URL.Query().Get("tid")

	accessCode := ""
	if auth := common.CtxGetAuth(r.Context()); auth != nil {
		accessCode = auth.(string)
	}
	if accessCode == "" {
		log.Printf("Invalid access code")
		http.Error(w, "Invalid access code", http.StatusBadRequest)
		return
	}

	account := account.Instance().GetAccount(accessCode)
	sshConfig := account.GetTool(toolId)

	if sshConfig == nil {
		log.Printf("Invalid SSH config")
		http.Error(w, "Invalid SSH config", http.StatusBadRequest)
		return
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("Upgrade error:", err)
		return
	}

	go p.handleSSHConnection(conn, sshConfig)
}

var sessions = make(map[*websocket.Conn]*sshSession)

type sshSession struct {
	session *ssh.Session
	stdin   io.WriteCloser
	user    string
}

func (p *Proxy) handleSSHConnection(conn *websocket.Conn, sshConfig *account.Tool) {
	session, stdin, err := p.connectToSSH(conn, sshConfig.Parameters)
	if err != nil {
		log.Printf("SSH connection failed for %s: %v\n", sshConfig.Name, err)
		conn.WriteMessage(websocket.BinaryMessage, []byte("SSH connection failed"))
		conn.Close()
		return
	}

	user := sshConfig.Name
	sessions[conn] = &sshSession{
		session: session,
		stdin:   stdin,
		user:    user,
	}

	defer func() {
		conn.Close()
		delete(sessions, conn)
		session.Close()
		log.Printf("SSH connection lost: %s", user)
	}()

	for {
		messageType, message, err := conn.ReadMessage()
		if err != nil {
			log.Printf("Read error from %s: %v\n", user, err)
			break
		}

		var resizeMsg struct {
			Type string `json:"type"`
			Cols int    `json:"cols"`
			Rows int    `json:"rows"`
		}
		if messageType == websocket.TextMessage {
			if err := json.Unmarshal(message, &resizeMsg); err == nil && resizeMsg.Type == "resize" {
				// Adjust SSH session window size
				if err := session.WindowChange(resizeMsg.Rows, resizeMsg.Cols); err != nil {
					log.Printf("Window change failed: %v", err)
				}
				continue
			}
		}

		_, err = stdin.Write(message)
		if err != nil {
			log.Printf("Write error to %s: %v\n", user, err)
			break
		}
	}
}

func (p *Proxy) connectToSSH(conn *websocket.Conn, sshConfg map[string]interface{}) (*ssh.Session, io.WriteCloser, error) {
	config := &ssh.ClientConfig{
		User: sshConfg["user"].(string),
		Auth: []ssh.AuthMethod{
			ssh.Password(sshConfg["pass"].(string)),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	}

	log.Printf("SSH connecting to: [%s]", sshConfg["url"].(string))

	client, err := ssh.Dial("tcp", sshConfg["url"].(string), config)
	if err != nil {
		log.Println("SSH connection failed:", err)
		return nil, nil, err
	}
	log.Printf("SSH connected.\r\n")

	session, err := client.NewSession()
	if err != nil {
		return nil, nil, err
	}

	stdin, err := session.StdinPipe()
	if err != nil {
		return nil, nil, err
	}

	stdout, err := session.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}

	stderr, err := session.StderrPipe()
	if err != nil {
		return nil, nil, err
	}

	go func() {
		io.Copy(&wsWriter{conn}, stdout)
	}()

	go func() {
		io.Copy(&wsWriter{conn}, stderr)
	}()

	// Request PTY
	err = session.RequestPty("xterm", 80, 40, ssh.TerminalModes{
		ssh.ECHO:   1,
		ssh.ICRNL:  1,
		ssh.ISIG:   1,
		ssh.IEXTEN: 1,
		ssh.OPOST:  1,
	})
	if err != nil {
		return nil, nil, err
	}

	err = session.Shell()
	if err != nil {
		return nil, nil, err
	}

	return session, stdin, nil
}

type wsWriter struct {
	conn *websocket.Conn
}

func (w *wsWriter) Write(p []byte) (n int, err error) {
	err = w.conn.WriteMessage(websocket.TextMessage, p)
	if err != nil {
		return 0, err
	}
	return len(p), nil
}
