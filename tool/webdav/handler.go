package webdav

import (
	"net/http"
	"strings"
	"time"

	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"golang.org/x/net/webdav"
)

type UserWebDAVHandler struct {
	handler   *webdav.Handler
	lastUsed  time.Time
	createdAt time.Time
}

func GetUserHandler(acc *account.Account, key string) (*UserWebDAVHandler, error) {
	conn, err := common.ProxyPool().GetConnection(key, func() (common.ProxyConnection, error) {
		handler := &webdav.Handler{
			FileSystem: &storageFS{
				account: acc,
				conf:    common.GetConfig().Webdav,
			},
			LockSystem: webdav.NewMemLS(),
			Logger: func(r *http.Request, err error) {
				if err != nil {
					// logger.Error("WebDav request error", "userId", userID, "error", err)
				}
			},
		}
		return &UserWebDAVHandler{
			handler:   handler,
			lastUsed:  time.Now(),
			createdAt: time.Now(),
		}, nil
	})

	if err != nil {
		return nil, err
	}
	return conn.(*UserWebDAVHandler), nil
}

func (s *UserWebDAVHandler) Close() error {
	if s.handler == nil {
		return nil
	}
	s.handler.FileSystem.(*storageFS).clearStatCache()
	logger.Info("Closing UserWebDAVHandler connection")
	return nil
}

func (s *UserWebDAVHandler) IsHealthy() bool {
	return true
}

func (s *UserWebDAVHandler) GetLastUsed() time.Time {
	return s.lastUsed
}

func (s *UserWebDAVHandler) SetLastUsed(t time.Time) {
	s.lastUsed = t
}

func (s *UserWebDAVHandler) GetCreatedAt() time.Time {
	return s.createdAt
}

type WebDAVHandler struct {
	conf *common.WebdavConfig
}

func NewWebDAVServer(conf *common.WebdavConfig) (*WebDAVHandler, error) {
	return &WebDAVHandler{
		conf: conf,
	}, nil
}

func authByWebdavAccount(r *http.Request) *account.Account {
	username, password, ok := r.BasicAuth()
	//logger.Info("WebDAV auth by WebDAV account.", "username", username, "password", password)
	if !ok {
		return nil
	}
	return account.Instance().GetAccountByWebDAV(username, password)
}

func (m *WebDAVHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var acc *account.Account
	acc = authByWebdavAccount(r)
	if acc == nil {
		logger.Error("WebDAV auth failed!!!!")
		w.Header().Set("WWW-Authenticate", `Basic realm="WebDAV"`)
		http.Error(w, "Need Authorize.", http.StatusUnauthorized)
		return
	}

	if len(acc.Fields.Properties.Webdav.Directory) <= 0 {
		for _, tool := range acc.Fields.Properties.Tools {
			if tool.Type == "webdav" || tool.Type == "s3" || tool.Type == "ssh" || tool.Type == "local" {
				dir := account.WebdavDirectory{
					Name:        tool.Parameters["displayName"].(string),
					Path:        tool.Name + ":",
					Permissions: "CRUD",
				}
				acc.Fields.Properties.Webdav.Directory = append(acc.Fields.Properties.Webdav.Directory, dir)
			}
		}
	}

	userHandler, err := GetUserHandler(acc, acc.Fields.ID)

	if err != nil {
		logger.Error("failed to init webdav.", "username", acc.Fields.UserId)
		http.Error(w, "failed to init webdav", 500)
		return
	}

	if !checkPermission(r.Method, strings.TrimPrefix(r.URL.Path, m.conf.Path), acc.Fields.Properties.Webdav.Directory) {
		http.Error(w, "No Access right.", http.StatusForbidden)
		return
	}

	userHandler.handler.ServeHTTP(w, r)
}

func checkPermission(method, path string, dirs []account.WebdavDirectory) bool {
	if path == "/" || path == "" {
		return true
	}
	var targetDir *account.WebdavDirectory
	for _, wd := range dirs {
		if strings.HasPrefix(path, "/"+wd.Name) {
			targetDir = &wd
			break
		}
	}
	if targetDir == nil {
		return false
	}

	perm := strings.ToUpper(targetDir.Permissions)
	switch method {
	case http.MethodPut, http.MethodPatch:
		return strings.Contains(perm, "U")
	case http.MethodDelete:
		return strings.Contains(perm, "D")
	case http.MethodPost, "MKCOL", "COPY", "MOVE":
		return strings.Contains(perm, "C")
	default:
		return true
	}
}
