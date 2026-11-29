package storage

import (
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
)

type LocalStorage struct {
	rootPath  string
	lastUsed  time.Time
	createdAt time.Time
}

func NewLocalStorage(rootPath string) (*LocalStorage, error) {
	os.MkdirAll(rootPath, 0755)
	return &LocalStorage{
		rootPath:  rootPath,
		lastUsed:  time.Now(),
		createdAt: time.Now(),
	}, nil
}

func (s *LocalStorage) Close() error {
	logger.Info("Closing LocalStorage connection")
	return nil
}

func (s *LocalStorage) IsHealthy() bool {
	return true
}

func (s *LocalStorage) GetLastUsed() time.Time {
	return s.lastUsed
}

func (s *LocalStorage) SetLastUsed(t time.Time) {
	s.lastUsed = t
}

func (s *LocalStorage) GetCreatedAt() time.Time {
	return s.createdAt
}

func (l *LocalStorage) List(fullPath string, offset, limit int) (*ListResult, error) {
	if limit <= 0 {
		limit = MAX_LIST_LIMIT
	}
	dir, err := os.Open(l.absolutePath(fullPath))
	if err != nil {
		return nil, err
	}
	defer dir.Close()

	entries, err := dir.ReadDir(-1)
	if err != nil {
		return nil, err
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir() != entries[j].IsDir() {
			return entries[i].IsDir()
		}
		return entries[i].Name() < entries[j].Name()
	})

	var files []common.Object
	for _, entry := range entries {
		info, _ := entry.Info()
		files = append(files, common.Object{
			Name:    entry.Name(),
			Path:    strings.ReplaceAll(filepath.Join(fullPath, entry.Name()), "\\", "/"),
			Size:    info.Size(),
			IsDir:   entry.IsDir(),
			ModTime: info.ModTime().Format(time.RFC3339),
		})
	}

	total := len(files)
	if offset < 0 {
		offset = 0
	}
	end := offset + limit
	if end > total {
		end = total
	}

	returnList := files[offset:end]
	if len(returnList) == 0 {
		returnList = []common.Object{}
	}
	return &ListResult{
		List:  returnList,
		Total: int64(total),
	}, nil
}

func (l *LocalStorage) ReadFile(fullPath string) (io.ReadCloser, error) {
	return os.Open(l.absolutePath(fullPath))
}

func (l *LocalStorage) WriteFile(fullPath string, content io.Reader) error {
	fullPath = l.absolutePath(fullPath)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return err
	}

	file, err := os.Create(fullPath)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = io.Copy(file, content)
	return err
}

func (l *LocalStorage) Delete(fullPath string) error {
	return os.Remove(l.absolutePath(fullPath))
}

func (l *LocalStorage) Purge(fullPath string) error {
	return os.RemoveAll(l.absolutePath(fullPath))
}

func (l *LocalStorage) Stat(fullPath string) (*common.Object, error) {
	info, err := os.Stat(l.absolutePath(fullPath))
	if err != nil {
		return nil, err
	}

	return &common.Object{
		Name:    info.Name(),
		Path:    strings.ReplaceAll(fullPath, "\\", "/"),
		Size:    info.Size(),
		IsDir:   info.IsDir(),
		ModTime: info.ModTime().Format(time.RFC3339),
	}, nil
}

func (l *LocalStorage) MkdirAll(fullPath string) error {
	return os.MkdirAll(l.absolutePath(fullPath), 0755)
}

func (l *LocalStorage) Copy(src, dst string) error {
	src = l.absolutePath(src)
	dst = l.absolutePath(dst)
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		relPath, _ := filepath.Rel(src, path)
		dstPath := filepath.Join(dst, relPath)

		if info.IsDir() {
			return os.MkdirAll(dstPath, info.Mode())
		}

		srcFile, _ := os.Open(path)
		defer srcFile.Close()
		dstFile, _ := os.Create(dstPath)
		defer dstFile.Close()
		_, err = io.Copy(dstFile, srcFile)
		return err
	})
}

func (l *LocalStorage) Move(src, dst string) error {
	if err := l.Copy(src, dst); err != nil {
		return err
	}
	return os.RemoveAll(l.absolutePath(src))
}

func (l *LocalStorage) CopyFile(sourcePath, destPath string) error {
	sourcePath = l.absolutePath(sourcePath)
	destPath = l.absolutePath(destPath)

	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return err
	}

	srcFile, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	dstFile, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	_, err = io.Copy(dstFile, srcFile)
	return err
}

func (l *LocalStorage) MoveFile(sourcePath, destPath string) error {
	sourcePath = l.absolutePath(sourcePath)
	destPath = l.absolutePath(destPath)

	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return err
	}
	return os.Rename(sourcePath, destPath)
}

func (l *LocalStorage) absolutePath(path string) string {
	root := strings.ReplaceAll(l.rootPath, "\\", "/")
	path = strings.ReplaceAll(path, "\\", "/")

	path = strings.TrimLeft(path, "/")
	root = strings.TrimRight(root, "/")
	return root + "/" + path
}
