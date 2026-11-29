package storage

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
)

type S3Storage struct {
	client    *oss.Client
	endpoint  string
	lastUsed  time.Time
	createdAt time.Time
}

func NewS3Storage(endpoint, accessKeyID, accessKeySecret string) (*S3Storage, error) {
	client, err := oss.New(endpoint, accessKeyID, accessKeySecret)
	if err != nil {
		return nil, fmt.Errorf("failed to create OSS client: %w", err)
	}

	return &S3Storage{
		client:    client,
		endpoint:  endpoint,
		createdAt: time.Now(),
		lastUsed:  time.Now(),
	}, nil
}

func (s *S3Storage) Close() error {
	if s.client != nil {
		logger.Info("Closing S3 connection, ", "endpoint", s.endpoint)
		return nil
	}

	return nil
}

func (s *S3Storage) IsHealthy() bool {
	return s.client != nil
}

func (s *S3Storage) GetLastUsed() time.Time {
	return s.lastUsed
}

func (s *S3Storage) SetLastUsed(t time.Time) {
	s.lastUsed = t
}

func (s *S3Storage) GetCreatedAt() time.Time {
	return s.createdAt
}

func (s *S3Storage) List(remotePath string, offset, limit int) (*ListResult, error) {
	if limit <= 0 || limit > MAX_LIST_LIMIT {
		limit = MAX_LIST_LIMIT
	}

	if remotePath == "" || remotePath == "/" {
		return s.listBuckets(offset, limit)
	}

	bucketName, actualPath, err := s.parseRemotePath(remotePath)
	if err != nil {
		return nil, err
	}

	bucket, err := s.client.Bucket(bucketName)
	if err != nil {
		return nil, fmt.Errorf("failed to get bucket %s: %w", bucketName, err)
	}

	return s.listBucketObjects(bucket, actualPath, offset, limit)
}

func (s *S3Storage) listBuckets(offset, limit int) (*ListResult, error) {
	result, err := s.client.ListBuckets()
	if err != nil {
		return nil, fmt.Errorf("failed to list buckets: %w", err)
	}

	items := make([]common.Object, 0)
	for i, bucket := range result.Buckets {
		if i < offset {
			continue
		}
		if len(items) >= limit {
			break
		}
		items = append(items, common.Object{
			IsBucket: true,
			IsDir:    true,
			MimeType: "",
			Name:     bucket.Name,
			Path:     "/" + bucket.Name,
			Size:     0,
			ModTime:  bucket.CreationDate.Format(time.RFC3339),
		})
	}

	return &ListResult{
		List:  items,
		Total: int64(len(result.Buckets)),
	}, nil
}

func (s *S3Storage) parseRemotePath(remotePath string) (bucketName string, actualPath string, err error) {
	remotePath = strings.TrimPrefix(remotePath, "/")
	parts := strings.SplitN(remotePath, "/", 2)

	if len(parts) == 0 || parts[0] == "" {
		return "", "", fmt.Errorf("invalid remote path format, expected /bucketName/path")
	}

	bucketName = parts[0]
	if len(parts) > 1 {
		actualPath = parts[1]
	}

	return bucketName, actualPath, nil
}

func (s *S3Storage) listBucketObjects(bucket *oss.Bucket, remotePath string, offset, limit int) (*ListResult, error) {
	remotePath = strings.Trim(remotePath, "/")
	if remotePath != "" {
		remotePath += "/"
	}

	marker := ""
	if offset > 0 {
		marker = remotePath
		for i := 0; i < offset; i++ {
			result, err := bucket.ListObjects(oss.Prefix(remotePath), oss.Marker(marker), oss.MaxKeys(1))
			if err != nil {
				return nil, err
			}
			if len(result.Objects) > 0 {
				marker = result.Objects[0].Key
			} else if len(result.CommonPrefixes) > 0 {
				marker = result.CommonPrefixes[0]
			} else {
				break
			}
		}
	}

	result, err := bucket.ListObjects(
		oss.Prefix(remotePath),
		oss.Marker(marker),
		oss.MaxKeys(limit),
		oss.Delimiter("/"),
	)
	if err != nil {
		return nil, err
	}

	items := make([]common.Object, 0)

	for _, prefix := range result.CommonPrefixes {
		dirName := strings.TrimSuffix(strings.TrimPrefix(prefix, remotePath), "/")
		if dirName == "" {
			continue
		}
		items = append(items, common.Object{
			IsBucket: false,
			MimeType: "",
			Name:     dirName,
			Path:     bucket.BucketName + "/" + strings.TrimSuffix(prefix, "/"),
			Size:     0,
			IsDir:    true,
			ModTime:  time.Now().Format(time.RFC3339),
		})
	}

	for _, obj := range result.Objects {
		if obj.Key == remotePath {
			continue
		}
		objName := strings.TrimPrefix(obj.Key, remotePath)
		if objName == "" || objName == "/" {
			continue
		}
		items = append(items, common.Object{
			IsBucket: false,
			MimeType: obj.Type,
			Name:     path.Base(obj.Key),
			Path:     bucket.BucketName + "/" + strings.TrimSuffix(obj.Key, "/"),
			Size:     obj.Size,
			IsDir:    false,
			ModTime:  obj.LastModified.Format(time.RFC3339),
		})
	}

	total := int64(len(items))

	return &ListResult{
		List:  items,
		Total: total,
	}, nil
}

func (s *S3Storage) Stat(remotePath string) (*common.Object, error) {
	var ErrNotFound = errors.New("object not found")
	bucketName, actualPath, err := s.parseRemotePath(remotePath)
	if err != nil {
		return nil, err
	}

	bucket, err := s.client.Bucket(bucketName)
	if err != nil {
		return nil, fmt.Errorf("failed to get bucket %s: %w", bucketName, err)
	}

	if actualPath == "" || actualPath == "/" {
		return &common.Object{
			IsBucket: true,
			MimeType: "",
			Name:     bucketName,
			Path:     actualPath,
			Size:     0,
			IsDir:    true,
			ModTime:  time.Now().Format(time.RFC3339),
		}, nil
	}

	key := strings.Trim(actualPath, "/")
	if key == "" {
		return nil, ErrNotFound
	}

	header, err := bucket.GetObjectMeta(key)
	if err == nil {
		return objectFromMeta(key, actualPath, header, strings.HasSuffix(actualPath, "/")), nil
	}
	if !isOssObjectNotFound(err) {
		logger.Error("failed to stat", "path", actualPath, "err", err)
		return nil, fmt.Errorf("failed to stat %s: %w", actualPath, err)
	}

	if !strings.HasSuffix(key, "/") {
		header, dirErr := bucket.GetObjectMeta(key + "/")
		if dirErr == nil {
			return objectFromMeta(key, actualPath, header, true), nil
		}
		if !isOssObjectNotFound(dirErr) {
			logger.Error("failed to stat", "path", actualPath, "err", dirErr)
			return nil, fmt.Errorf("failed to stat %s: %w", actualPath, dirErr)
		}
	}

	result, err := bucket.ListObjects(oss.Prefix(key+"/"), oss.MaxKeys(1))
	if err != nil {
		logger.Error("failed to stat", "path", actualPath, "err", err)
		return nil, fmt.Errorf("failed to stat %s: %w", actualPath, err)
	}
	if len(result.Objects) > 0 || len(result.CommonPrefixes) > 0 {
		return &common.Object{
			IsBucket: false, MimeType: "", Name: path.Base(key),
			Path: actualPath, Size: 0, IsDir: true,
			ModTime: time.Now().Format(time.RFC3339),
		}, nil
	}

	return nil, ErrNotFound
}

func isOssObjectNotFound(err error) bool {
	var serviceErr oss.ServiceError
	if errors.As(err, &serviceErr) {
		return serviceErr.StatusCode == http.StatusNotFound
	}
	return false
}

func objectFromMeta(key, actualPath string, header http.Header, isDir bool) *common.Object {
	var size int64
	if v := header.Get(oss.HTTPHeaderContentLength); v != "" {
		size, _ = strconv.ParseInt(v, 10, 64)
	}

	modTime := time.Now()
	if v := header.Get(oss.HTTPHeaderLastModified); v != "" {
		if t, parseErr := http.ParseTime(v); parseErr == nil {
			modTime = t
		}
	}

	return &common.Object{
		IsBucket: false,
		MimeType: header.Get(oss.HTTPHeaderContentType),
		Name:     path.Base(key),
		Path:     actualPath,
		Size:     size,
		IsDir:    isDir,
		ModTime:  modTime.Format(time.RFC3339),
	}
}

func (s *S3Storage) ReadFile(remotePath string) (io.ReadCloser, error) {
	bucketName, actualPath, err := s.parseRemotePath(remotePath)
	if err != nil {
		return nil, err
	}

	bucket, err := s.client.Bucket(bucketName)
	if err != nil {
		return nil, fmt.Errorf("failed to get bucket %s: %w", bucketName, err)
	}

	body, err := bucket.GetObject(actualPath)
	if err != nil {
		return nil, err
	}
	return body, nil
}

func (s *S3Storage) WriteFile(remotePath string, content io.Reader) error {
	bucketName, actualPath, err := s.parseRemotePath(remotePath)
	if err != nil {
		return err
	}

	bucket, err := s.client.Bucket(bucketName)
	if err != nil {
		return fmt.Errorf("failed to get bucket %s: %w", bucketName, err)
	}

	dir := path.Dir(actualPath)
	if dir != "." && dir != "/" {
		if err := s.MkdirAll(bucketName + "/" + dir); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", dir, err)
		}
	}

	data, err := io.ReadAll(content)
	if err != nil {
		return err
	}

	return bucket.PutObject(actualPath, bytes.NewReader(data))
}

func (s *S3Storage) Delete(remotePath string) error {
	bucketName, actualPath, err := s.parseRemotePath(remotePath)
	if err != nil {
		return err
	}

	bucket, err := s.client.Bucket(bucketName)
	if err != nil {
		return fmt.Errorf("failed to get bucket %s: %w", bucketName, err)
	}

	return bucket.DeleteObject(actualPath)
}

func (s *S3Storage) Purge(remotePath string) error {
	bucketName, actualPath, err := s.parseRemotePath(remotePath)
	if err != nil {
		return err
	}

	bucket, err := s.client.Bucket(bucketName)
	if err != nil {
		return fmt.Errorf("failed to get bucket %s: %w", bucketName, err)
	}

	actualPath = strings.Trim(actualPath, "/")
	if actualPath != "" {
		actualPath += "/"
	}

	marker := ""
	for {
		result, err := bucket.ListObjects(
			oss.Prefix(actualPath),
			oss.MaxKeys(1000),
			oss.Marker(marker),
		)
		if err != nil {
			return err
		}

		keys := make([]string, 0, len(result.Objects))
		for _, obj := range result.Objects {
			keys = append(keys, obj.Key)
		}

		if len(keys) > 0 {
			bucket.DeleteObjects(keys)
		}

		if !result.IsTruncated {
			break
		}
		marker = result.NextMarker
	}
	return nil
}

func (s *S3Storage) MkdirAll(remotePath string) error {
	bucketName, actualPath, err := s.parseRemotePath(remotePath)
	if err != nil {
		return err
	}

	if actualPath == "" || actualPath == "/" {
		return nil
	}

	bucket, err := s.client.Bucket(bucketName)
	if err != nil {
		return fmt.Errorf("failed to get bucket %s: %w", bucketName, err)
	}

	actualPath = strings.Trim(actualPath, "/")
	parts := strings.Split(actualPath, "/")

	var currentPath string
	for _, part := range parts {
		currentPath += part + "/"
		exists, err := bucket.IsObjectExist(currentPath)
		if err != nil {
			return err
		}
		if !exists {
			err := bucket.PutObject(currentPath, bytes.NewReader([]byte{}))
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func (s *S3Storage) GetFileLink(remotePath string, expires time.Duration) (string, error) {
	bucketName, actualPath, err := s.parseRemotePath(remotePath)
	if err != nil {
		return "", err
	}

	bucket, err := s.client.Bucket(bucketName)
	if err != nil {
		return "", fmt.Errorf("failed to get bucket %s: %w", bucketName, err)
	}

	signedURL, err := bucket.SignURL(actualPath, oss.HTTPGet, int64(expires.Seconds()))
	if err != nil {
		return "", err
	}
	return signedURL, nil
}

func (s *S3Storage) Attributes(remotePath string, flags map[string]string, clear bool) error {
	bucketName, actualPath, err := s.parseRemotePath(remotePath)
	if err != nil {
		return err
	}

	bucket, err := s.client.Bucket(bucketName)
	if err != nil {
		return fmt.Errorf("failed to get bucket %s: %w", bucketName, err)
	}

	if clear {
		return bucket.SetObjectMeta(actualPath)
	}

	var options []oss.Option
	for k, v := range flags {
		options = append(options, oss.Meta(k, v))
	}

	_, err = bucket.GetObjectMeta(actualPath, options...)
	return err
}

func getContentType(fileName string) string {
	ext := strings.ToLower(filepath.Ext(fileName))
	switch ext {
	case ".html", ".htm":
		return "text/html"
	case ".css":
		return "text/css"
	case ".js":
		return "application/javascript"
	case ".json":
		return "application/json"
	case ".xml":
		return "application/xml"
	case ".txt":
		return "text/plain"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".pdf":
		return "application/pdf"
	case ".zip":
		return "application/zip"
	case ".md":
		return "text/markdown"
	case ".csv":
		return "text/csv"
	case ".xlsx", ".xls":
		return "application/vnd.ms-excel"
	case ".doc", ".docx":
		return "application/msword"
	default:
		return "application/octet-stream"
	}
}

func (s *S3Storage) GetDownloadURL(remotePath string, expires time.Duration) (*url.URL, error) {
	bucketName, actualPath, err := s.parseRemotePath(remotePath)
	if err != nil {
		return nil, err
	}

	bucket, err := s.client.Bucket(bucketName)
	if err != nil {
		return nil, fmt.Errorf("failed to get bucket %s: %w", bucketName, err)
	}

	signedURL, err := bucket.SignURL(actualPath, oss.HTTPGet, int64(expires.Seconds()))
	if err != nil {
		return nil, err
	}
	return url.Parse(signedURL)
}

func (s *S3Storage) Copy(srcPath, dstPath string) error {
	srcBucket, srcPrefix, _ := s.parseRemotePath(srcPath)
	dstBucket, dstPrefix, _ := s.parseRemotePath(dstPath)

	srcBucketObj, err := s.client.Bucket(srcBucket)
	if err != nil {
		return fmt.Errorf("failed to get source bucket %s: %w", srcBucket, err)
	}
	dstBucketObj, err := s.client.Bucket(dstBucket)
	if err != nil {
		return fmt.Errorf("failed to get destination bucket %s: %w", dstBucket, err)
	}

	// Ensure srcPrefix ends with / for directory listing
	if !strings.HasSuffix(srcPrefix, "/") {
		srcPrefix += "/"
	}
	if !strings.HasSuffix(dstPrefix, "/") {
		dstPrefix += "/"
	}

	marker := ""
	for {
		result, err := srcBucketObj.ListObjects(
			oss.Prefix(srcPrefix),
			oss.Marker(marker),
			oss.MaxKeys(1000),
		)
		if err != nil {
			return fmt.Errorf("failed to list objects in %s: %w", srcPrefix, err)
		}

		for _, obj := range result.Objects {
			srcKey := obj.Key
			// skip directory objects
			if strings.HasSuffix(srcKey, "/") {
				continue
			}
			relKey := srcKey[len(srcPrefix):]
			dstKey := dstPrefix + relKey

			_, err := dstBucketObj.CopyObject(srcKey, dstKey)
			if err != nil {
				return fmt.Errorf("failed to copy %s to %s: %w", srcKey, dstKey, err)
			}
		}

		if !result.IsTruncated {
			break
		}
		if len(result.Objects) == 0 {
			break
		}
		marker = result.Objects[len(result.Objects)-1].Key
	}
	return nil
}

func (s *S3Storage) Move(srcPath, dstPath string) error {
	if err := s.Copy(srcPath, dstPath); err != nil {
		return err
	}
	return s.Purge(srcPath)
}

func (s *S3Storage) CopyFile(sourcePath, destPath string) error {
	srcBucketName, srcActualPath, err := s.parseRemotePath(sourcePath)
	if err != nil {
		return err
	}

	dstBucketName, dstActualPath, err := s.parseRemotePath(destPath)
	if err != nil {
		return err
	}

	if srcBucketName == dstBucketName {
		bucket, err := s.client.Bucket(srcBucketName)
		if err != nil {
			return fmt.Errorf("failed to get bucket %s: %w", srcBucketName, err)
		}
		_, err = bucket.CopyObject(srcActualPath, dstActualPath)
		return err
	}

	_, err = s.client.Bucket(srcBucketName)
	if err != nil {
		return fmt.Errorf("failed to get source bucket %s: %w", srcBucketName, err)
	}

	dstBucket, err := s.client.Bucket(dstBucketName)
	if err != nil {
		return fmt.Errorf("failed to get destination bucket %s: %w", dstBucketName, err)
	}

	_, err = dstBucket.CopyObjectFrom(srcBucketName, srcActualPath, dstActualPath)
	return err
}

func (s *S3Storage) MoveFile(sourcePath, destPath string) error {
	if err := s.CopyFile(sourcePath, destPath); err != nil {
		return err
	}
	return s.Delete(sourcePath)
}
