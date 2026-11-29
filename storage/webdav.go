package storage

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
)

type WebDAVStorage struct {
	baseURL   string
	username  string
	password  string
	client    *http.Client
	lastUsed  time.Time
	createdAt time.Time
}

func NewWebDAVStorage(baseURL, username, password string) (*WebDAVStorage, error) {
	return &WebDAVStorage{
		baseURL:   baseURL,
		username:  username,
		password:  password,
		client:    &http.Client{},
		lastUsed:  time.Now(),
		createdAt: time.Now(),
	}, nil
}

func (s *WebDAVStorage) Close() error {
	if s.client != nil {
		logger.Info("Closing WebDAV connection, ", "baseURL", s.baseURL)
	}
	return nil
}

func (s *WebDAVStorage) IsHealthy() bool {
	return s.client != nil
}

func (s *WebDAVStorage) GetLastUsed() time.Time {
	return s.lastUsed
}

func (s *WebDAVStorage) SetLastUsed(t time.Time) {
	s.lastUsed = t
}

func (s *WebDAVStorage) GetCreatedAt() time.Time {
	return s.createdAt
}

type multistatus struct {
	XMLName   xml.Name   `xml:"multistatus"`
	Responses []response `xml:"response"`
}

type response struct {
	Href     string     `xml:"href"`
	Propstat []propstat `xml:"propstat"`
}

type propstat struct {
	Prop   prop   `xml:"prop"`
	Status string `xml:"status"`
}

type prop struct {
	Collection      *struct{} `xml:"resourcetype>collection"`
	ContentLength   *int64    `xml:"getcontentlength"`
	GetLastModified *struct {
		Time time.Time `xml:",innerxml"`
	} `xml:"getlastmodified"`
	GetContentType *string `xml:"getcontenttype"`
}

func (s *WebDAVStorage) Stat(remotePath string) (*common.Object, error) {
	propfindReq, err := s.newPropfindRequest(remotePath, "0")
	if err != nil {
		return nil, err
	}

	resp, err := s.doRequest(propfindReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusMultiStatus {
		return nil, fmt.Errorf("stat failed with status: %d", resp.StatusCode)
	}

	var ms multistatus
	if err := xml.NewDecoder(resp.Body).Decode(&ms); err != nil {
		return nil, err
	}

	if len(ms.Responses) == 0 {
		return nil, fmt.Errorf("file not found: %s", remotePath)
	}

	response := ms.Responses[0]
	name := path.Base(response.Href)

	var isDir bool
	for _, ps := range response.Propstat {
		if ps.Prop.Collection != nil {
			isDir = true
			break
		}
	}

	var size int64
	var modTime string
	var mimeType string

	for _, ps := range response.Propstat {
		if ps.Prop.ContentLength != nil {
			size = *ps.Prop.ContentLength
		}
		if ps.Prop.GetLastModified != nil {
			modTime = ps.Prop.GetLastModified.Time.Format(time.RFC3339)
		}
		if ps.Prop.GetContentType != nil {
			mimeType = *ps.Prop.GetContentType
		}
	}

	return &common.Object{
		IsBucket: false,
		MimeType: mimeType,
		Name:     name,
		Path:     remotePath,
		Size:     size,
		IsDir:    isDir,
		ModTime:  modTime,
	}, nil
}

func (s *WebDAVStorage) ReadFile(remotePath string) (io.ReadCloser, error) {
	req, err := http.NewRequest("GET", s.formatURL(remotePath), nil)
	if err != nil {
		return nil, err
	}

	resp, err := s.doRequest(req)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("read file failed with status: %d", resp.StatusCode)
	}

	return resp.Body, nil
}

func (s *WebDAVStorage) WriteFile(remotePath string, content io.Reader) error {
	file := filepath.Base(remotePath)
	remote := strings.TrimSuffix(strings.TrimSuffix(remotePath, file), "/")
	if err := s.MkdirAll(remote); err != nil {
		logger.Error("Failed to create directory: %v", err)
		return err
	}

	req, err := http.NewRequest("PUT", s.formatURL(remotePath), content)
	if err != nil {
		return err
	}

	resp, err := s.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// 201 Created or 204 No Content are both success
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("write file failed with status: %d", resp.StatusCode)
	}

	return nil
}

func (s *WebDAVStorage) Delete(remotePath string) error {
	req, err := http.NewRequest("DELETE", s.formatURL(remotePath), nil)
	if err != nil {
		return err
	}

	resp, err := s.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("delete failed with status: %d", resp.StatusCode)
	}

	return nil
}

func (s *WebDAVStorage) Purge(remotePath string) error {
	return s.Delete(remotePath)
}

func (s *WebDAVStorage) List(remotePath string, offset, limit int) (*ListResult, error) {
	if limit <= 0 {
		limit = MAX_LIST_LIMIT
	}

	dirPath := remotePath
	if !strings.HasSuffix(dirPath, "/") {
		dirPath += "/"
	}

	propfindReq, err := s.newPropfindRequest(dirPath, "1") // Depth: 1 list subdirectories
	if err != nil {
		return nil, err
	}

	resp, err := s.doRequest(propfindReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusMultiStatus {
		return nil, fmt.Errorf("list failed with status: %d", resp.StatusCode)
	}

	var ms multistatus
	if err := xml.NewDecoder(resp.Body).Decode(&ms); err != nil {
		return nil, err
	}

	var items []common.Object
	for i := 1; i < len(ms.Responses); i++ {
		response := ms.Responses[i]
		name := path.Base(response.Href)
		if name == "" || name == "." {
			continue
		}

		var isDir bool
		var size int64
		var modTime string
		var mimeType string

		for _, ps := range response.Propstat {
			if ps.Prop.Collection != nil {
				isDir = true
			}
			if ps.Prop.ContentLength != nil {
				size = *ps.Prop.ContentLength
			}
			if ps.Prop.GetLastModified != nil {
				modTime = ps.Prop.GetLastModified.Time.Format(time.RFC3339)
			}
			if ps.Prop.GetContentType != nil {
				mimeType = *ps.Prop.GetContentType
			}
		}

		itemPath := strings.TrimSuffix(remotePath, "/") + "/" + strings.TrimPrefix(name, "/")
		if !strings.HasPrefix(itemPath, "/") {
			itemPath = "/" + itemPath
		}

		decodeName, _ := url.PathUnescape(name)
		if decodeName == "" {
			decodeName = name
		}
		decodePath, _ := url.PathUnescape(itemPath)
		if decodePath == "" {
			decodePath = itemPath
		}
		items = append(items, common.Object{
			IsBucket: false,
			MimeType: mimeType,
			Name:     decodeName,
			//Path:   response.Href,
			Path:    decodePath,
			Size:    size,
			IsDir:   isDir,
			ModTime: modTime,
		})
	}

	total := int64(len(items))

	start := offset
	if start >= len(items) {
		items = []common.Object{}
	} else {
		end := start + limit
		if end > len(items) {
			end = len(items)
		}
		items = items[start:end]
	}

	return &ListResult{
		List:  items,
		Total: total,
	}, nil
}

func (s *WebDAVStorage) newPropfindRequest(remotePath, depth string) (*http.Request, error) {
	url := s.formatURL(remotePath)

	propfindBody := `<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:">
  <d:allprop/>
</d:propfind>`
	req, err := http.NewRequest("PROPFIND", url, bytes.NewBufferString(propfindBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/xml")
	req.Header.Set("Depth", depth)
	return req, nil
}

func (s *WebDAVStorage) doRequest(req *http.Request) (*http.Response, error) {
	req.SetBasicAuth(s.username, s.password)
	return s.client.Do(req)
}

func (s *WebDAVStorage) createDir(remotePath string) error {
	req, err := http.NewRequest("MKCOL", s.formatURL(remotePath), nil)
	if err != nil {
		return err
	}

	resp, err := s.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// 201 Created SUCCESS
	// 409 Conflict Parent directory does not exist
	// 405 Method Not Allowed Path already exists
	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("create dir failed with status: %d", resp.StatusCode)
	}

	return nil
}

func (s *WebDAVStorage) MkdirAll(remotePath string) error {
	if after, ok := strings.CutPrefix(remotePath, "/"); ok {
		remotePath = after
	}
	if before, ok := strings.CutSuffix(remotePath, "/"); ok {
		remotePath = before
	}
	parts := strings.Split(remotePath, "/")

	var currentPath string
	for _, part := range parts {
		currentPath += part

		_, err := s.Stat(currentPath)
		if err == nil {
			currentPath += "/"
			continue
		}

		err = s.createDir(currentPath)
		if err != nil {
			return fmt.Errorf("failed to create directory %s: %w", currentPath, err)
		}
		currentPath += "/"
	}

	return nil
}

func (s *WebDAVStorage) Copy(srcPath, dstPath string) error {
	return s.webdavMethod("COPY", srcPath, dstPath, "infinity")
}

func (s *WebDAVStorage) Move(srcPath, dstPath string) error {
	return s.webdavMethod("MOVE", srcPath, dstPath, "infinity")
}

func (s *WebDAVStorage) webdavMethod(method, srcPath, dstPath, depth string) error {
	srcURL := s.formatURL(srcPath)
	dstURL := s.formatURL(dstPath)

	req, _ := http.NewRequest(method, srcURL, nil)
	req.Header.Set("Destination", dstURL)
	req.Header.Set("Depth", depth) // infinity means recursive

	resp, err := s.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s failed with status: %d", method, resp.StatusCode)
	}
	return nil
}

func (s *WebDAVStorage) CopyFile(sourcePath, destPath string) error {
	return s.webdavMethod("COPY", sourcePath, destPath, "0")
}

func (s *WebDAVStorage) MoveFile(sourcePath, destPath string) error {
	return s.webdavMethod("MOVE", sourcePath, destPath, "")
}

func (s *WebDAVStorage) formatURL(remotePath string) string {
	return strings.TrimRight(s.baseURL, "/") + "/" + strings.TrimLeft(remotePath, "/")
}
