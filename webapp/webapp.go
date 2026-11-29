//go:build without_static

package webapp

import (
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/go-chi/chi/v5"
	"github.com/newsunlab86/yunshe/common"
)

type WebApp struct {
	config *common.WebApp
}

func NewWebApp(config *common.WebApp) *WebApp {
	return &WebApp{config: config}
}

func (app *WebApp) HandleWebApp(r chi.Router) {
	staticRoot := "./webapp/static"
	r.Handle("/*", http.StripPrefix(app.config.Path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqPath := r.URL.Path
		if reqPath == "" {
			reqPath = "/"
		}
		fullPath := filepath.Join(staticRoot, reqPath)

		fileInfo, err := os.Stat(fullPath)
		fileExists := err == nil && !fileInfo.IsDir()

		if fileExists {
			http.FileServer(http.Dir(staticRoot)).ServeHTTP(w, r)
		} else {
			indexPath := filepath.Join(staticRoot, "index.html")
			indexFile, err := os.Open(indexPath)
			defer func() {
				if indexFile != nil {
					indexFile.Close()
				}
			}()
			if err != nil {
				log.Printf("failed to open index.html: %v", err)
				http.Error(w, "index.html not found", http.StatusNotFound)
				return
			}

			defer w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, err = io.Copy(w, indexFile)
			if err != nil {
				log.Printf("failed to write index.html: %v", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}
	})))
}
