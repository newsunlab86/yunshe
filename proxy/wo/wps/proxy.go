package wps

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/newsunlab86/yunshe/common"
)

type Proxy struct {
	_config *common.ProxyWebOfficeConfig
	config  *Config
}

func NewProxy(_config *common.ProxyWebOfficeConfig) *Proxy {
	p := &Proxy{
		_config: _config,
	}
	return p
}

func (p *Proxy) HandleWPS(r chi.Router) {
	provider := NewSessionProvider(p)
	config := Config{
		BaseProvider:      provider,
		UserProvider:      provider,
		WatermarkProvider: provider,
		EditProvider:      provider,
		VersionProvider:   provider,
		Logger:            DefaultLogger(),
		Prefix:            "",
	}
	p.config = &config
	//r.Options("/*", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

	r.Post("/session", p.wrapHandlerFunc(p.createSession))
	r.Delete("/session/{file_id}", p.wrapHandlerFunc(p.deleteSession))
	r.Get("/session/{file_id}/download", p.DownloadFile)

	r.Get("/v3/3rd/files/{file_id}", p.wrapHandlerFunc(p.getFiles))
	r.Get("/v3/3rd/files/{file_id}/download", p.wrapHandlerFunc(p.getFilesDownload))
	r.Get("/v3/3rd/files/{file_id}/permission", p.wrapHandlerFunc(p.getFilesPermission))

	if p.config.UserProvider != nil {
		r.Get("/v3/3rd/users", p.wrapHandlerFunc(p.getUsers))
	}

	if p.config.WatermarkProvider != nil {
		r.Get("/v3/3rd/files/{file_id}/watermark", p.wrapHandlerFunc(p.getFilesWatermark))
	}

	if p.config.EditProvider != nil {
		r.Post("/v3/3rd/files/{file_id}/upload", p.wrapHandlerFunc(p.postFilesUpload))
		r.Put("/v3/3rd/files/{file_id}/name", p.wrapHandlerFunc(p.putFilesRename))
	}

	if p.config.VersionProvider != nil {
		r.Get("/v3/3rd/files/{file_id}/versions", p.wrapHandlerFunc(p.getFilesVersions))
		r.Get("/v3/3rd/files/{file_id}/versions/{version}", p.wrapHandlerFunc(p.getFilesVersion))
		r.Get("/v3/3rd/files/{file_id}/versions/{version}/download", p.wrapHandlerFunc(p.getFilesVersionDownload))
	}
}

func (s *Proxy) wrapHandlerFunc(f func(w http.ResponseWriter, r *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		begin := time.Now()
		data, err := f(w, r)
		cost := time.Since(begin)

		if err != nil {
			var respErr *Error
			if e, ok := err.(*Error); ok {
				respErr = e
			} else {
				respErr = ErrInternalError.WithMessage(err.Error())
			}

			w.WriteHeader(respErr.StatusCode())
			json.NewEncoder(w).Encode(&Reply{Code: respErr.Code(), Message: respErr.Message()})
			s.config.Logger.Error("%s %s code=%d message=%s cost=%s", r.Method, r.RequestURI, respErr.Code(), respErr.Message(), cost.String())
		} else {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(&Reply{Code: OK, Data: data})
			s.config.Logger.Info("%s %s code=OK cost=%s", r.Method, r.RequestURI, cost.String())
		}
	}
}

func (s *Proxy) DownloadFile(w http.ResponseWriter, r *http.Request) {
	fileID := chi.URLParam(r, "file_id")
	s.config.Logger.Info("Downloading file: %s", fileID)

	if r.Header.Get("Referer") != "https://solution.wps.cn" {
		s.config.Logger.Error("DownloadFile(): invalid referer")
		http.Error(w, "invalid referer", http.StatusForbidden)
		return
	}

	sessionProvider, ok := s.config.BaseProvider.(*SessionProvider)
	if !ok {
		s.config.Logger.Error("create session: failed to convert BaseProvider to SessionProvider")
		http.Error(w, "invalid BaseProvider type", http.StatusInternalServerError)
		return
	}

	file, ok := sessionProvider.GetSession(fileID)
	if !ok {
		s.config.Logger.Error("create session: failed to convert BaseProvider to SessionProvider")
		http.Error(w, ErrFileNotExists.Message(), http.StatusNotFound)
		return
	}

	/*versionID := chi.URLParam(r, "version")
	if versionID == "" {
		http.ServeContent(w, r, file.info.name, file.info.modifyTime, bytes.NewReader(file.info.content))
		return
	}
	for _, v := range file.versions {
		if strconv.Itoa(int(v.version)) == versionID {
			http.ServeContent(w, r, v.name, v.modifyTime, bytes.NewReader(v.content))
			return
		}
	}*/

	http.ServeContent(w, r, file.fileInfo.Name, file.fileInfo.ModTime.When, file.file)
	file.file.Close()
}

func (s *Proxy) getFiles(w http.ResponseWriter, r *http.Request) (any, error) {
	ctx := ParseContext(r)
	return s.config.GetFile(ctx, chi.URLParam(r, "file_id"))
}

func (s *Proxy) getFilesDownload(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.config.GetFileDownload(ParseContext(r), chi.URLParam(r, "file_id"))
}

func (s *Proxy) getFilesPermission(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.config.GetFilePermission(ParseContext(r), chi.URLParam(r, "file_id"))
}

func (s *Proxy) getUsers(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.config.GetUsers(ParseContext(r), r.URL.Query()["user_ids"])
}

func (s *Proxy) getFilesWatermark(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.config.GetFileWatermark(ParseContext(r), chi.URLParam(r, "file_id"))
}

func (s *Proxy) postFilesUpload(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.config.UpdateFile(ParseContext(r), chi.URLParam(r, "file_id"), &UpdateFile1PhaseArgs{
		Name: r.URL.Query().Get("name"),
	})
}

func (s *Proxy) putFilesRename(w http.ResponseWriter, r *http.Request) (any, error) {
	return nil, s.config.RenameFile(ParseContext(r), chi.URLParam(r, "file_id"), &RenameFileArgs{
		Name: r.URL.Query().Get("name"),
	})
}

func (s *Proxy) getFilesVersions(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.config.GetFileVersions(ParseContext(r), chi.URLParam(r, "file_id"), 0, 0)
}

func (s *Proxy) getFilesVersion(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.config.GetFileVersion(ParseContext(r), chi.URLParam(r, "file_id"), 0)
}

func (s *Proxy) getFilesVersionDownload(w http.ResponseWriter, r *http.Request) (any, error) {
	return s.config.GetFileVersionDownload(ParseContext(r), chi.URLParam(r, "file_id"), 0)
}

func (s *Proxy) createSession(w http.ResponseWriter, r *http.Request) (any, error) {
	err := r.ParseMultipartForm(10 << 20) // 10MB cache
	if err != nil {
		s.config.Logger.Error("create session: parse multipart form", err)
		return nil, fmt.Errorf("parse form failed: %w", err)
	}

	serverStr := r.FormValue("server")
	var serverMap map[string]interface{}
	if serverStr != "" {
		err = json.Unmarshal([]byte(serverStr), &serverMap)
		if err != nil {
			s.config.Logger.Error("create session: parse server json", err)
			return nil, fmt.Errorf("parse server json failed: %w", err)
		}
	}

	fs := r.FormValue("fs")
	remote := r.FormValue("remote")
	if fs == "" || remote == "" {
		err = fmt.Errorf("fs or remote is empty")
		s.config.Logger.Error("create session: empty fs/remote", err)
		return nil, err
	}

	fileInfoStr := r.FormValue("fileInfo")
	if fileInfoStr == "" {
		err = fmt.Errorf("fileInfoStr is empty")
		s.config.Logger.Error("create session: empty fileInfoStr", err)
		return nil, err
	}

	file, fileHeader, err := r.FormFile("file")
	if err != nil {
		s.config.Logger.Error("create session: get form file", err)
		return nil, fmt.Errorf("get file failed: %w", err)
	}

	sessionProvider, ok := s.config.BaseProvider.(*SessionProvider)
	if !ok {
		s.config.Logger.Error("create session: failed to convert BaseProvider to SessionProvider")
		file.Close()
		return nil, fmt.Errorf("invalid BaseProvider type")
	}
	fileID, err := sessionProvider.CreateSession(serverMap, fs, remote, fileInfoStr, file, fileHeader)
	if err != nil {
		file.Close()
		s.config.Logger.Error("create session: create session failed", err)
		return nil, err
	}

	return map[string]string{"file_id": fileID}, nil
}

func (s *Proxy) deleteSession(w http.ResponseWriter, r *http.Request) (any, error) {
	fileID := chi.URLParam(r, "file_id")
	sessionProvider, ok := s.config.BaseProvider.(*SessionProvider)
	if !ok {
		s.config.Logger.Error("create session: failed to convert BaseProvider to SessionProvider")
		return nil, fmt.Errorf("invalid BaseProvider type")
	}
	sessionProvider.DeleteSession(fileID)
	return map[string]string{"file_id": fileID}, nil
}
