package storage

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type SFTPStorage struct {
	baseURL  string
	username string
	password string
	client   *ssh.Client
	sftp     *sftp.Client

	lastUsed  time.Time
	createdAt time.Time
}

func NewSFTPStorage(baseURL, username, password string) (*SFTPStorage, error) {
	config := &ssh.ClientConfig{
		User: username,
		Auth: []ssh.AuthMethod{
			ssh.Password(password),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	}

	sshClient, err := ssh.Dial("tcp", baseURL, config)
	if err != nil {
		return nil, fmt.Errorf("SSH connection failed: %w", err)
	}

	sftpClient, err := sftp.NewClient(sshClient)
	if err != nil {
		sshClient.Close()
		return nil, fmt.Errorf("failed to create SFTP client: %w", err)
	}

	return &SFTPStorage{
		baseURL:   baseURL,
		username:  username,
		password:  password,
		client:    sshClient,
		sftp:      sftpClient,
		lastUsed:  time.Now(),
		createdAt: time.Now(),
	}, nil
}

func (s *SFTPStorage) Close() error {
	if s.sftp != nil {
		s.sftp.Close()
	}
	if s.client != nil {
		logger.Info("Closing SFTP connection, ", "baseURL", s.baseURL)
		return s.client.Close()
	}
	return nil
}

func (s *SFTPStorage) IsHealthy() bool {
	return s.client != nil && s.sftp != nil
}

func (s *SFTPStorage) GetLastUsed() time.Time {
	return s.lastUsed
}

func (s *SFTPStorage) SetLastUsed(t time.Time) {
	s.lastUsed = t
}

func (s *SFTPStorage) GetCreatedAt() time.Time {
	return s.createdAt
}

func (s *SFTPStorage) List(remotePath string, offset, limit int) (*ListResult, error) {
	if limit <= 0 {
		limit = MAX_LIST_LIMIT
	}
	remotePath = formatPath(remotePath)

	entries, err := s.sftp.ReadDir(remotePath)
	if err != nil {
		return nil, fmt.Errorf("failed to list directory: %w", err)
	}

	items := make([]common.Object, 0)
	for _, entry := range entries {
		name := entry.Name()
		if name == "." || name == ".." {
			continue
		}

		fullPath := path.Join(remotePath, name)
		fullPath = strings.TrimPrefix(fullPath, "/")

		modTime := ""
		if !entry.ModTime().IsZero() {
			modTime = entry.ModTime().Format("2006-01-02 15:04:05")
		}

		items = append(items, common.Object{
			IsBucket: false,
			IsDir:    entry.IsDir(),
			Size:     entry.Size(),
			Name:     name,
			Path:     fullPath,
			ModTime:  modTime,
		})
	}

	total := len(items)
	start := offset
	if start < 0 {
		start = 0
	}
	if start >= total {
		start = total
	}

	end := start + limit
	if limit <= 0 || end > total {
		end = total
	}

	paginatedItems := items[start:end]

	return &ListResult{
		Total: int64(total),
		List:  paginatedItems,
	}, nil
}

func (s *SFTPStorage) Stat(remotePath string) (*common.Object, error) {
	remotePath = formatPath(remotePath)

	info, err := s.sftp.Stat(remotePath)
	if err != nil || info == nil {
		if err == os.ErrNotExist {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to stat file: %w", err)
	}

	modTime := ""
	if !info.ModTime().IsZero() {
		modTime = info.ModTime().Format(time.RFC3339)
	}

	return &common.Object{
		IsBucket: false,
		IsDir:    info.IsDir(),
		Size:     info.Size(),
		MimeType: "",
		ModTime:  modTime,
		Name:     filepath.Base(remotePath),
		Path:     strings.TrimPrefix(remotePath, "/"),
	}, nil
}

func (s *SFTPStorage) ReadFile(remotePath string) (io.ReadCloser, error) {
	remotePath = formatPath(remotePath)

	file, err := s.sftp.Open(remotePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}

	return file, nil
}

func (s *SFTPStorage) WriteFile(remotePath string, content io.Reader) error {
	remotePath = formatPath(remotePath)

	parentDir := filepath.Dir(remotePath)
	if parentDir != "." && parentDir != "/" {
		if err := s.MkdirAll(parentDir); err != nil {
			return fmt.Errorf("failed to create parent directory: %w", err)
		}
	}

	file, err := s.sftp.Create(remotePath)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	defer file.Close()

	written, err := io.Copy(file, content)
	if err != nil {
		return fmt.Errorf("failed to write file: %w", err)
	}

	info, err := file.Stat()
	if err == nil && info.Size() != written {
		return fmt.Errorf("file size mismatch after write: expected %d, got %d", written, info.Size())
	}

	return nil
}

func (s *SFTPStorage) Delete(remotePath string) error {
	remotePath = formatPath(remotePath)

	info, err := s.sftp.Stat(remotePath)
	if err != nil {
		return fmt.Errorf("failed to stat: %w", err)
	}

	if info.IsDir() {
		return s.sftp.RemoveDirectory(remotePath)
	}

	return s.sftp.Remove(remotePath)
}

func (s *SFTPStorage) Purge(remotePath string) error {
	remotePath = formatPath(remotePath)
	return s.removePath(remotePath)
}

func formatPath(remotePath string) string {
	// All for linux format
	if remotePath == "" {
		return "/"
	}
	remotePath = strings.ReplaceAll(remotePath, "\\", "/")
	if !strings.HasPrefix(remotePath, "/") {
		remotePath = "/" + remotePath
	}
	return remotePath
}

func (s *SFTPStorage) removePath(remotePath string) error {
	remotePath = formatPath(remotePath)

	info, err := s.sftp.Stat(remotePath)
	if err != nil {
		return err
	}

	if !info.IsDir() {
		return s.sftp.Remove(remotePath)
	}

	entries, err := s.sftp.ReadDir(remotePath)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if entry.Name() == "." || entry.Name() == ".." {
			continue
		}

		childPath := filepath.Join(remotePath, entry.Name())
		if err := s.removePath(childPath); err != nil {
			return err
		}
	}

	return s.sftp.RemoveDirectory(remotePath)
}

func (s *SFTPStorage) MkdirAll(remotePath string) error {
	remotePath = formatPath(remotePath)
	if remotePath == "/" {
		return nil
	}

	return s.sftp.MkdirAll(remotePath)
}

func (s *SFTPStorage) Copy(srcPath, dstPath string) error {
	return s.copyRecursive(srcPath, dstPath)
}

func (s *SFTPStorage) copyRecursive(src, dst string) error {
	src = formatPath(src)
	dst = formatPath(dst)

	info, err := s.sftp.Stat(src)
	if err != nil {
		return fmt.Errorf("failed to stat source %s: %w", src, err)
	}

	if info.IsDir() {
		if err := s.sftp.MkdirAll(dst); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", dst, err)
		}
		entries, err := s.sftp.ReadDir(src)
		if err != nil {
			return fmt.Errorf("failed to read directory %s: %w", src, err)
		}

		for _, entry := range entries {
			if entry.Name() == "." || entry.Name() == ".." {
				continue
			}
			srcPath := path.Join(src, entry.Name())
			dstPath := path.Join(dst, entry.Name())
			if err := s.copyRecursive(srcPath, dstPath); err != nil {
				return err
			}
		}
	} else {
		if err := s.sftp.MkdirAll(path.Dir(dst)); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", path.Dir(dst), err)
		}

		srcFile, err := s.sftp.Open(src)
		if err != nil {
			return fmt.Errorf("failed to open source file %s: %w", src, err)
		}
		defer srcFile.Close()

		dstFile, err := s.sftp.Create(dst)
		if err != nil {
			return fmt.Errorf("failed to create destination file %s: %w", dst, err)
		}
		defer dstFile.Close()

		_, err = io.Copy(dstFile, srcFile)
		if err != nil {
			return fmt.Errorf("failed to copy file from %s to %s: %w", src, dst, err)
		}
		return nil
	}
	return nil
}

func (s *SFTPStorage) Move(srcPath, dstPath string) error {
	srcPath = formatPath(srcPath)
	dstPath = formatPath(dstPath)
	return s.sftp.Rename(srcPath, dstPath)
}

func (s *SFTPStorage) CopyFile(sourcePath, destPath string) error {
	sourcePath = formatPath(sourcePath)
	destPath = formatPath(destPath)

	if err := s.sftp.MkdirAll(path.Dir(destPath)); err != nil {
		return fmt.Errorf("failed to create parent directory: %w", err)
	}

	srcFile, err := s.sftp.Open(sourcePath)
	if err != nil {
		return fmt.Errorf("failed to open source file: %w", err)
	}
	defer srcFile.Close()

	dstFile, err := s.sftp.Create(destPath)
	if err != nil {
		return fmt.Errorf("failed to create destination file: %w", err)
	}
	defer dstFile.Close()

	_, err = io.Copy(dstFile, srcFile)
	return err
}

func (s *SFTPStorage) MoveFile(sourcePath, destPath string) error {
	sourcePath = formatPath(sourcePath)
	destPath = formatPath(destPath)
	return s.sftp.Rename(sourcePath, destPath)
}
