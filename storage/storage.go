package storage

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
)

const MAX_LIST_LIMIT = 1000

type Storage interface {
	List(path string, offset, limit int) (*ListResult, error)
	ReadFile(path string) (io.ReadCloser, error)
	WriteFile(path string, content io.Reader) error
	Delete(path string) error
	Purge(path string) error
	Stat(path string) (*common.Object, error)
	MkdirAll(remotePath string) error
	Move(sourcePath, destPath string) error
	Copy(sourcePath, destPath string) error
	MoveFile(sourcePath, destPath string) error
	CopyFile(sourcePath, destPath string) error
}

type ListResult struct {
	List  []common.Object `json:"list"`
	Total int64           `json:"total"`
}

func CopyFile(src, dst Storage, srcPath, dstPath string) error {
	object, err := src.ReadFile(srcPath)
	if err != nil {
		return err
	}
	defer object.Close()

	err = dst.WriteFile(dstPath, object)
	if err != nil {
		return err
	}
	return nil
}

func MoveFile(src, dst Storage, srcPath, dstPath string) error {
	if err := CopyFile(src, dst, srcPath, dstPath); err != nil {
		return err
	}
	if err := src.Delete(srcPath); err != nil {
		return err
	}
	return nil
}

func Copy(src, dst Storage, srcPath, dstPath string) error {
	if err := dst.MkdirAll(dstPath); err != nil {
		return fmt.Errorf("failed to create destination directory: %w", err)
	}
	return copyRecursive(src, dst, srcPath, dstPath)
}

func copyRecursive(src, dst Storage, srcPath, dstPath string) error {
	listResp, err := src.List(srcPath, 0, 10000)
	if err != nil {
		return fmt.Errorf("failed to list source path %s: %w", srcPath, err)
	}
	allItems := listResp.List

	for _, item := range allItems {
		//logger.Info("copyRecursive", "srcPath", srcPath, "dstPath", dstPath, "item", item)

		// src/sub/subfile.txt -> dst/sub/subfile.txt
		dstItemPath := dstPath + strings.TrimPrefix(item.Path, srcPath)

		if item.IsDir {
			if err := dst.MkdirAll(dstItemPath); err != nil {
				logger.Error("MkdirAll failed", "dstItemPath", dstItemPath, "mkdirErr", err)
				return fmt.Errorf("failed to create directory %s: %w", dstItemPath, err)
			}
			if err := copyRecursive(src, dst, item.Path, dstItemPath); err != nil {
				logger.Error("copyRecursive failed", "dstItemPath", dstItemPath, "copyErr", err)
				return err
			}
			//logger.Info("copyRecursive success", "srcPath", srcPath, "dstPath", dstPath, "itemPath", item.Path, "dstItemPath", dstItemPath)
		} else {
			reader, err := src.ReadFile(item.Path)
			if err != nil {
				logger.Error("ReadFile failed", "readErr", err)
				return fmt.Errorf("failed to read file %s: %w", item.Path, err)
			}

			writeErr := dst.WriteFile(dstItemPath, reader)
			reader.Close()

			if writeErr != nil {
				logger.Error("WriteFile failed", "dstItemPath", dstItemPath, "writeErr", writeErr)
				return fmt.Errorf("failed to write file %s: %w", dstItemPath, writeErr)
			}

			//logger.Info("WriteFile success", "dstItemPath", dstItemPath)
		}
	}
	return nil
}

func Move(src, dst Storage, srcPath, dstPath string) error {
	if err := Copy(src, dst, srcPath, dstPath); err != nil {
		return fmt.Errorf("failed to copy: %w", err)
	}

	if err := src.Purge(srcPath); err != nil {
		return fmt.Errorf("failed to purge source after copy: %w", err)
	}

	return nil
}

func GetStorageData(key string) (Storage, error) {
	return GetStorage(common.GetConfig().Account.Storage.Type, common.GetConfig().Account.Storage.Parameters, key)
}

func GetStorage(storageType string, storageConfig map[string]interface{}, key string) (Storage, error) {
	conn, err := common.ProxyPool().GetConnection(key, func() (common.ProxyConnection, error) {
		switch storageType {
		case "s3":
			return NewS3Storage(
				storageConfig["endpoint"].(string),
				storageConfig["access_key_id"].(string),
				storageConfig["secret_access_key"].(string),
			)
		case "ssh":
			return NewSFTPStorage(
				storageConfig["url"].(string),
				storageConfig["user"].(string),
				storageConfig["pass"].(string),
			)
		case "webdav":
			baseUrl := storageConfig["url"].(string)
			if !strings.HasPrefix(baseUrl, "http") {
				baseUrl = fmt.Sprintf("http://%s:%d%s", common.GetConfig().Host, common.GetConfig().Port, baseUrl)
			}
			return NewWebDAVStorage(
				baseUrl,
				storageConfig["user"].(string),
				storageConfig["pass"].(string),
			)
		case "rclone":
			return NewRcloneStorage(
				storageConfig["url"].(string),
				storageConfig["user"].(string),
				storageConfig["pass"].(string),
			)
		case "local":
			return NewLocalStorage(storageConfig["localDirectory"].(string))
		case "ding":
			return NewDingDriveStorage(
				"", //ding4d5736b5e2691562f5bf40eda33b7ba0
				storageConfig["robot_client_id"].(string),
				storageConfig["robot_secret_id"].(string),
				storageConfig["user_id"].(string),
			)
		}
		return nil, errors.New("Invalid storage type")
	})

	if err != nil {
		return nil, err
	}
	switch storageType {
	case "s3":
		return conn.(*S3Storage), nil
	case "ssh":
		return conn.(*SFTPStorage), nil
	case "webdav":
		return conn.(*WebDAVStorage), nil
	case "rclone":
		return conn.(*RcloneStorage), nil
	case "local":
		return conn.(*LocalStorage), nil
	case "ding":
		return conn.(*DingDriveStorage), nil
	default:
	}
	return nil, errors.New("Invalid storage type")
}
