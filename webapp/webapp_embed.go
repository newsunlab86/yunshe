//go:build !without_static

package webapp

import (
	"embed"
	"io"
	"io/fs"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/newsunlab86/yunshe/common"
)

//go:embed static/*
var webappFiles embed.FS

type WebApp struct {
	config *common.WebApp
}

func NewWebApp(config *common.WebApp) *WebApp {
	return &WebApp{config: config}
}

func (app *WebApp) HandleWebApp(r chi.Router) {
	staticFS, err := fs.Sub(webappFiles, "static")
	if err != nil {
		log.Fatalf("failed to create sub fs: %v", err)
	}
	httpFS := http.FS(staticFS)

	r.Handle("/*", http.StripPrefix(app.config.Path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqPath := r.URL.Path
		if reqPath == "" {
			reqPath = "/"
		}

		file, err := httpFS.Open(reqPath)
		if err == nil {
			defer file.Close()

			fileInfo, err := file.Stat()
			if err == nil && !fileInfo.IsDir() {
				modTime := fileInfo.ModTime()
				lastModified := modTime.UTC().Format(http.TimeFormat)

				ifModifiedSince := r.Header.Get("If-Modified-Since")
				if ifModifiedSince != "" {
					if since, err := http.ParseTime(ifModifiedSince); err == nil {
						if since.Equal(modTime) || since.After(modTime) {
							w.WriteHeader(http.StatusNotModified)
							return
						}
					}
				}

				w.Header().Set("Last-Modified", lastModified)
				w.Header().Set("Cache-Control", "public, max-age=3600") // cache 1 hour

				http.ServeContent(w, r, reqPath, modTime, file.(io.ReadSeeker))
				return
			}
		}

		indexFile, err := httpFS.Open("/index.html")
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

		indexFileInfo, err := indexFile.Stat()
		if err != nil {
			log.Printf("failed to stat index.html: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}

		modTime := indexFileInfo.ModTime()
		lastModified := modTime.UTC().Format(http.TimeFormat)
		ifModifiedSince := r.Header.Get("If-Modified-Since")
		if ifModifiedSince != "" {
			if since, err := http.ParseTime(ifModifiedSince); err == nil {
				if since.Equal(modTime) || since.After(modTime) {
					w.WriteHeader(http.StatusNotModified)
					return
				}
			}
		}

		w.Header().Set("Last-Modified", lastModified)
		w.Header().Set("Cache-Control", "no-cache, public, max-age=300")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, err = io.Copy(w, indexFile)
		if err != nil {
			log.Printf("failed to write index.html: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}
	})))
}
