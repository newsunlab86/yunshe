package common

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

var ExeFileModTime = GetExecutableModTime().Format("2006-01-02 15:04:05")

// ProxyError log error and return a HTTP 526 error with the message
func ProxyError(w http.ResponseWriter, err error) {
	log.Println(err)
	http.Error(w, err.Error(), 526)
}

// ProxyErrorf log error and return a HTTP 526 error with the message
func ProxyErrorf(w http.ResponseWriter, format string, args ...interface{}) {
	ProxyError(w, fmt.Errorf(format, args...))
}

func IsWebSocketUpgrade(r *http.Request) bool {
	return strings.ToLower(r.Header.Get("Connection")) == "upgrade" &&
		strings.ToLower(r.Header.Get("Upgrade")) == "websocket"
}

func TunnelWebsocketMessages(src, dst *websocket.Conn, connId string) {
	defer func() {
		_ = src.Close()
		_ = dst.Close()
		log.Printf("WebSocket tunnel [%s] closed.", connId)
	}()

	for {
		msgType, r, err := src.NextReader()
		if err != nil {
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				log.Printf("User WebSocket [%s] closed normally: %v", connId, err)
			} else {
				log.Printf("User WebSocket [%s] read error: %v", connId, err)
			}
			return
		}

		w, err := dst.NextWriter(msgType)
		if err != nil {
			log.Printf("Proxy WebSocket [%s] create writer error: %v", connId, err)
			return
		}

		if _, err := io.Copy(w, r); err != nil {
			log.Printf("WebSocket [%s] copy data error: %v", connId, err)
			_ = w.Close()
			return
		}

		if err := w.Close(); err != nil {
			log.Printf("Proxy WebSocket [%s] close writer error: %v", connId, err)
			return
		}

		//log.Printf("Websocket message tunnel To Proxy: %s", connId)
	}
}

func GetRobotProxyClient() *http.Client {
	transport := &http.Transport{}
	return &http.Client{
		Transport: transport,
	}
}

func DownloadFile(url string) ([]byte, error) {
	if url == "" {
		return nil, errors.New("url is empty")
	}

	client := GetRobotProxyClient()

	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// Check HTTP status code
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("failed to download file: " + resp.Status)
	}

	// Read response body
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func GetExecutableModTime() time.Time {
	exePath, err := os.Executable()
	if err != nil {
		return time.Time{}
	}

	realExePath, err := filepath.EvalSymlinks(exePath)
	if err != nil {
		realExePath = exePath
	}

	fileInfo, err := os.Stat(realExePath)
	if err != nil {
		return time.Time{}
	}

	return fileInfo.ModTime()
}

func GetExecDir() string {
	exePath, err := os.Executable()
	if err != nil {
		return ""
	}

	realExePath, err := filepath.EvalSymlinks(exePath)
	if err != nil {
		realExePath = exePath
	}

	return filepath.Dir(realExePath)
}

func Encrypt(aesKey, plainText string) (string, error) {
	if plainText == "" {
		return "", nil
	}
	if len(plainText) > 16 {
		return "", errors.New("plainText length must be less than 16")
	}

	key := make([]byte, 32)
	copy(key, []byte(aesKey))
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	cipherText := gcm.Seal(nonce, nonce, []byte(plainText), nil)

	return base64.StdEncoding.EncodeToString(cipherText), nil
}

func Decrypt(aesKey, cipherText string) (string, error) {
	if cipherText == "" {
		return "", nil
	}
	if len(cipherText) < 16 {
		return cipherText, nil
	}

	data, err := base64.StdEncoding.DecodeString(cipherText)
	if err != nil {
		return "", err
	}

	key := make([]byte, 32)
	copy(key, []byte(aesKey))
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonceSize := gcm.NonceSize()
	nonce, cipherTextByte := data[:nonceSize], data[nonceSize:]

	plainText, err := gcm.Open(nil, nonce, cipherTextByte, nil)
	if err != nil {
		return "", err
	}

	return string(plainText), nil
}
