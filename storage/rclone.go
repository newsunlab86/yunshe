package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
)

type RcloneStorage struct {
	addr      string
	user      string
	pass      string
	client    *http.Client
	lastUsed  time.Time
	createdAt time.Time
}

func NewRcloneStorage(addr, user, pass string) (*RcloneStorage, error) {
	return &RcloneStorage{
		addr:      addr,
		user:      user,
		pass:      pass,
		client:    &http.Client{},
		lastUsed:  time.Now(),
		createdAt: time.Now(),
	}, nil
}

func (s *RcloneStorage) Close() error {
	if s.client != nil {
		logger.Info("Closing Rclone connection, ", "addr", s.addr)
	}
	return nil
}

func (s *RcloneStorage) IsHealthy() bool {
	return s.client != nil
}

func (s *RcloneStorage) GetLastUsed() time.Time {
	return s.lastUsed
}

func (s *RcloneStorage) SetLastUsed(t time.Time) {
	s.lastUsed = t
}

func (s *RcloneStorage) GetCreatedAt() time.Time {
	return s.createdAt
}

func (r *RcloneStorage) parseRemote(path string) (string, string) {
	if path == "" {
		return "", ""
	}
	idx := strings.Index(path, "/")
	if idx == -1 {
		if !strings.HasSuffix(path, ":") {
			path += ":"
		}
		return path, ""
	}
	fs := path[:idx]
	if !strings.HasSuffix(fs, ":") {
		fs += ":"
	}
	return fs, path[idx+1:]
}

func (s *RcloneStorage) doRequest(req *http.Request) (*http.Response, error) {
	req.SetBasicAuth(s.user, s.pass)
	if req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return s.client.Do(req)
}

// Path: fs/remote
func (r *RcloneStorage) List(path string, offset, limit int) (*ListResult, error) {
	if limit <= 0 {
		limit = MAX_LIST_LIMIT
	}
	fs, remote := r.parseRemote(path)
	if fs == "" {
		fsList, err := r.ListAllRemotes()
		if err != nil {
			return nil, err
		}
		return &ListResult{
			List:  fsList,
			Total: int64(len(fsList)),
		}, nil
	}

	body := map[string]interface{}{
		"fs":         fs,
		"remote":     remote,
		"offset":     offset,
		"limit":      limit,
		"totalCount": true,
	}

	data, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, r.addr+"/operations/list", bytes.NewBuffer(data))
	if err != nil {
		return nil, err
	}
	resp, err := r.doRequest(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result ListResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	for i, item := range result.List {
		item.Path = fmt.Sprintf("%s/%s", fs, item.Path)
		result.List[i] = item
	}

	return &result, nil
}

func (r *RcloneStorage) ReadFile(path string) (io.ReadCloser, error) {
	// [cc7ca485-49ca-4470-b669-5410bfa9977e:]/aliyuns3:/newsun-note/notes.txt?t=1789283134844 or
	// aliyuns3:/newsun-note/upload-test/go.go
	// [aliyuns3:]/newsun-note/notes.txt?t=1789283134844

	fs, remote := r.parseRemote(path)
	if fs == "" {
		return nil, fmt.Errorf("fs is empty")
	}
	if strings.Count(remote, ":") >= 1 {
		// remote format: aliyuns3:/newsun-note/notes.txt?t=1789283134844
		// need to convert to: [aliyuns3:]/newsun-note/notes.txt?t=1789283134844
		fs, remote = r.parseRemote(remote)
	}

	url := fmt.Sprintf("%s/[%s]/%s", r.addr, fs, remote)
	logger.Info("Reading file from Rclone, ", "url", url)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := r.doRequest(req)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, fmt.Errorf("read file failed, status code: %d", resp.StatusCode)
	}

	return resp.Body, nil
}

func (r *RcloneStorage) MkdirAll(remotePath string) error {
	fs, remote := r.parseRemote(remotePath)
	if fs == "" {
		return fmt.Errorf("fs is empty")
	}

	body := map[string]interface{}{
		"fs":     fs,
		"remote": remote,
	}
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal request body failed: %v", err)
	}

	req, err := http.NewRequest("POST", r.addr+"/operations/mkdir", bytes.NewBuffer(data))
	if err != nil {
		return fmt.Errorf("create request failed: %v", err)
	}

	resp, err := r.doRequest(req)
	if err != nil {
		return fmt.Errorf("mkdir request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("mkdir failed for %s, status code: %d", remote, resp.StatusCode)
	}

	return nil
}

func (r *RcloneStorage) WriteFile(path string, content io.Reader) error {
	fs, remote := r.parseRemote(path)
	if fs == "" {
		return fmt.Errorf("fs is empty")
	}
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	file := filepath.Base(path)
	remote = strings.TrimSuffix(strings.TrimSuffix(remote, file), "/")

	part, err := writer.CreateFormFile("file", file)
	if err != nil {
		return err
	}

	_, err = io.Copy(part, content)
	if err != nil {
		return err
	}

	err = writer.Close()
	if err != nil {
		return err
	}

	url := r.addr + "/operations/uploadfile?fs=" + url.QueryEscape(fs) + "&remote=" + url.QueryEscape(remote)
	logger.Info("Uploading file to Rclone, ", "url", url)
	req, err := http.NewRequest("POST", url, body)
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := r.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	responseBody, err := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("upload file failed, status code: %d, resp: %s", resp.StatusCode, string(responseBody))
	}

	if err != nil {
		return fmt.Errorf("failed to read response after successful upload: %v", err)
	}

	if strings.Contains(string(responseBody), "ERROR") {
		return fmt.Errorf("upload failed with response: %s", string(responseBody))
	}

	return nil
}

func (r *RcloneStorage) Delete(path string) error {
	fs, remote := r.parseRemote(path)
	if fs == "" {
		return fmt.Errorf("fs is empty")
	}
	body := map[string]interface{}{
		"fs":     fs,
		"remote": remote,
	}
	data, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", r.addr+"/operations/deletefile", bytes.NewBuffer(data))
	resp, err := r.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("delete file failed, status code: %d", resp.StatusCode)
	}

	return nil
}

func (r *RcloneStorage) Purge(path string) error {
	fs, remote := r.parseRemote(path)
	if fs == "" {
		return fmt.Errorf("fs is empty")
	}
	body := map[string]interface{}{
		"fs":     fs,
		"remote": remote,
	}
	data, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", r.addr+"/operations/purge", bytes.NewBuffer(data))
	resp, err := r.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("delete file failed, status code: %d", resp.StatusCode)
	}

	return nil
}

func (r *RcloneStorage) Stat(path string) (*common.Object, error) {
	fs, remote := r.parseRemote(path)
	if fs == "" && remote == "" {
		return nil, fmt.Errorf("fs and remote path is empty")
	}
	if fs == "" {
		return r.getRemoteConfig(remote)
	}

	body := map[string]interface{}{
		"fs":     fs,
		"remote": remote,
	}
	data, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", r.addr+"/operations/stat", bytes.NewBuffer(data))
	resp, err := r.doRequest(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == 200 {
		var fileInfo common.Object

		if err := json.NewDecoder(resp.Body).Decode(&fileInfo); err != nil {
			return nil, err
		}

		fileInfo.Path = path

		return &fileInfo, nil
	}

	return nil, os.ErrNotExist
}

func (s *RcloneStorage) ListAllRemotes() ([]common.Object, error) {
	remotes, err := s.ListRemotes()
	if err != nil {
		return []common.Object{}, fmt.Errorf("list remotes failed: %w", err)
	}

	var configList []common.Object
	for _, name := range remotes {
		cfg, err := s.getRemoteConfig(name)
		if err != nil {
			continue
		}

		configList = append(configList, *cfg)
	}

	return configList, nil
}

func (r *RcloneStorage) ListRemotes() ([]string, error) {
	req, err := http.NewRequest(
		http.MethodPost,
		r.addr+"/config/listremotes",
		bytes.NewBufferString("{}"),
	)
	if err != nil {
		return nil, err
	}

	resp, err := r.doRequest(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("listremotes api failed, status: %d", resp.StatusCode)
	}

	var result struct {
		Remotes []string `json:"remotes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	return result.Remotes, nil
}

func (r *RcloneStorage) getRemoteConfig(name string) (*common.Object, error) {
	body := map[string]string{"name": name}
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest(
		http.MethodPost,
		r.addr+"/config/get",
		bytes.NewBuffer(data),
	)
	if err != nil {
		return nil, err
	}

	resp, err := r.doRequest(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("config/get api failed for %s, status: %d", name, resp.StatusCode)
	}
	var rawCfg map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&rawCfg); err != nil {
		return nil, err
	}
	return &common.Object{
		IsBucket: true,
		IsDir:    true,
		Size:     0,
		Name:     name,
		Path:     name,
		MimeType: "",
		ModTime:  time.Now().Format(time.RFC3339),
	}, nil
}

func (r *RcloneStorage) Copy(srcPath, dstPath string) error {
	body := map[string]interface{}{
		"srcFs": srcPath,
		"dstFs": dstPath,
	}

	data, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", r.addr+"/sync/copy", bytes.NewBuffer(data))

	resp, err := r.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("copy failed, status: %d", resp.StatusCode)
	}
	return nil
}

func (r *RcloneStorage) Move(srcPath, dstPath string) error {
	body := map[string]interface{}{
		"srcFs": srcPath,
		"dstFs": dstPath,
	}

	data, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", r.addr+"/sync/move", bytes.NewBuffer(data))

	resp, err := r.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("move failed, status: %d", resp.StatusCode)
	}
	return nil
}

func (r *RcloneStorage) CopyFile(sourcePath, destPath string) error {
	srcFs, srcRemote := r.parseRemote(sourcePath)
	dstFs, dstRemote := r.parseRemote(destPath)

	body := map[string]interface{}{
		"srcFs":     srcFs,
		"srcRemote": srcRemote,
		"dstFs":     dstFs,
		"dstRemote": dstRemote,
	}

	data, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", r.addr+"/operations/copyfile", bytes.NewBuffer(data))

	resp, err := r.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("copyfile failed, status: %d", resp.StatusCode)
	}
	return nil
}

func (r *RcloneStorage) MoveFile(sourcePath, destPath string) error {
	srcFs, srcRemote := r.parseRemote(sourcePath)
	dstFs, dstRemote := r.parseRemote(destPath)

	body := map[string]interface{}{
		"srcFs":     srcFs,
		"srcRemote": srcRemote,
		"dstFs":     dstFs,
		"dstRemote": dstRemote,
	}

	data, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", r.addr+"/operations/movefile", bytes.NewBuffer(data))

	resp, err := r.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("movefile failed, status: %d", resp.StatusCode)
	}
	return nil
}
