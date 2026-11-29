package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/dasheng/utils"
	"github.com/newsunlab86/yunshe/storage"
)

var localToRemoteCopyToolInfo = &schema.ToolInfo{
	Name: "local_to_remote_copy",
	Desc: `Copy file or directory from local filesystem to remote storage
- local_path: Local file or directory path (relative to task directory, or absolute path)
- storage_name: Remote storage service name (configured in user settings)
- remote_path: Destination path in remote storage

Note: This tool automatically detects whether the local path is a file or directory and handles accordingly.`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"local_path": {
			Type:     "string",
			Desc:     "Local file or directory path (relative or absolute)",
			Required: true,
		},
		"storage_name": {
			Type:     "string",
			Desc:     "Remote storage service name",
			Required: true,
		},
		"remote_path": {
			Type:     "string",
			Desc:     "Destination path in remote storage",
			Required: true,
		},
	}),
}

var remoteToLocalCopyToolInfo = &schema.ToolInfo{
	Name: "remote_to_local_copy",
	Desc: `Copy file or directory from remote storage to local filesystem
- storage_name: Remote storage service name (configured in user settings)
- remote_path: Source file or directory path in remote storage
- local_path: Destination local file or directory path (relative to task directory, or absolute path)

Note: This tool automatically detects whether the remote path is a file or directory and handles accordingly.`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"storage_name": {
			Type:     "string",
			Desc:     "Remote storage service name",
			Required: true,
		},
		"remote_path": {
			Type:     "string",
			Desc:     "Source file or directory path in remote storage",
			Required: true,
		},
		"local_path": {
			Type:     "string",
			Desc:     "Destination local file or directory path (relative or absolute)",
			Required: true,
		},
	}),
}

var localToRemoteMoveToolInfo = &schema.ToolInfo{
	Name: "local_to_remote_move",
	Desc: `Move file or directory from local filesystem to remote storage (copy then delete source)
- local_path: Local file or directory path (relative to task directory, or absolute path)
- storage_name: Remote storage service name (configured in user settings)
- remote_path: Destination path in remote storage

Note: This tool moves files or directories by copying to remote storage first, then deleting the local source.`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"local_path": {
			Type:     "string",
			Desc:     "Local file or directory path (relative or absolute)",
			Required: true,
		},
		"storage_name": {
			Type:     "string",
			Desc:     "Remote storage service name",
			Required: true,
		},
		"remote_path": {
			Type:     "string",
			Desc:     "Destination path in remote storage",
			Required: true,
		},
	}),
}

var remoteToLocalMoveToolInfo = &schema.ToolInfo{
	Name: "remote_to_local_move",
	Desc: `Move file or directory from remote storage to local filesystem (copy then delete source)
- storage_name: Remote storage service name (configured in user settings)
- remote_path: Source file or directory path in remote storage
- local_path: Destination local file or directory path (relative to task directory, or absolute path)

Note: This tool moves files or directories by copying to local first, then deleting the remote source.`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"storage_name": {
			Type:     "string",
			Desc:     "Remote storage service name",
			Required: true,
		},
		"remote_path": {
			Type:     "string",
			Desc:     "Source file or directory path in remote storage",
			Required: true,
		},
		"local_path": {
			Type:     "string",
			Desc:     "Destination local file or directory path (relative or absolute)",
			Required: true,
		},
	}),
}

func NewLocalToRemoteCopyTool() tool.InvokableTool {
	return &localToRemoteCopyTool{}
}

type localToRemoteCopyTool struct{}

func (r *localToRemoteCopyTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return localToRemoteCopyToolInfo, nil
}

type localToRemoteCopyInput struct {
	LocalPath   string `json:"local_path"`
	StorageName string `json:"storage_name"`
	RemotePath  string `json:"remote_path"`
}

func (r *localToRemoteCopyTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun local_to_remote_copy.", "argumentsInJSON", argumentsInJSON)
	input := &localToRemoteCopyInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.LocalPath == "" {
		return "local_path cannot be empty", nil
	}
	if input.StorageName == "" {
		return "storage_name cannot be empty", nil
	}
	if input.RemotePath == "" {
		return "remote_path cannot be empty", nil
	}

	acc := common.CtxGetAccount(ctx).(*account.Account)
	if acc == nil {
		return "Failed to get account information", nil
	}
	storageTool := acc.GetToolByName(input.StorageName)
	if storageTool == nil {
		return fmt.Sprintf("Storage configuration not found: %s", input.StorageName), nil
	}

	absLocalPath, pathOk := utils.TaskAbsPath(ctx, input.LocalPath)
	if pathOk {
		return copyLocalToRemote(absLocalPath, storageTool, input.RemotePath)
	}

	interrupt, err := DoApproval(ctx, r, "remote_storage", "remote_storage_write", argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Command approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	return copyLocalToRemote(input.LocalPath, storageTool, input.RemotePath)
}

func copyLocalToRemote(localPath string, storageTool *account.Tool, remotePath string) (string, error) {
	absLocalPath, err := filepath.Abs(localPath)
	if err != nil {
		return fmt.Sprintf("Invalid local path: %v", err), nil
	}

	sourceInfo, err := os.Stat(absLocalPath)
	if err != nil {
		return fmt.Sprintf("Local path does not exist: %v", err), nil
	}

	localStore, err := storage.NewLocalStorage(filepath.Dir(absLocalPath))
	if err != nil {
		return fmt.Sprintf("Failed to create local storage client: %v", err), nil
	}

	remoteStore, err := storage.GetStorage(storageTool.Type, storageTool.Parameters, storageTool.Name)
	if err != nil {
		return fmt.Sprintf("Failed to create storage client: %v", err), nil
	}

	relPath := filepath.Base(absLocalPath)

	if sourceInfo.IsDir() {
		if err := storage.Copy(localStore, remoteStore, relPath, remotePath); err != nil {
			return fmt.Sprintf("Failed to copy directory: %v", err), nil
		}
		return fmt.Sprintf("Successfully copied directory %s to %s:%s", absLocalPath, storageTool.Name, remotePath), nil
	}

	if err := storage.CopyFile(localStore, remoteStore, relPath, remotePath); err != nil {
		return fmt.Sprintf("Failed to copy to remote storage: %v", err), nil
	}

	return fmt.Sprintf("Successfully copied %s to %s:%s", absLocalPath, storageTool.Name, remotePath), nil
}

func NewRemoteToLocalCopyTool() tool.InvokableTool {
	return &remoteToLocalCopyTool{}
}

type remoteToLocalCopyTool struct{}

func (r *remoteToLocalCopyTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return remoteToLocalCopyToolInfo, nil
}

type remoteToLocalCopyInput struct {
	StorageName string `json:"storage_name"`
	RemotePath  string `json:"remote_path"`
	LocalPath   string `json:"local_path"`
}

func (r *remoteToLocalCopyTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun remote_to_local_copy.", "argumentsInJSON", argumentsInJSON)
	input := &remoteToLocalCopyInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.StorageName == "" {
		return "storage_name cannot be empty", nil
	}
	if input.RemotePath == "" {
		return "remote_path cannot be empty", nil
	}
	if input.LocalPath == "" {
		return "local_path cannot be empty", nil
	}

	acc := common.CtxGetAccount(ctx).(*account.Account)
	if acc == nil {
		return "Failed to get account information", nil
	}
	storageTool := acc.GetToolByName(input.StorageName)
	if storageTool == nil {
		return fmt.Sprintf("Storage configuration not found: %s", input.StorageName), nil
	}

	absLocalPath, pathOk := utils.TaskAbsPath(ctx, input.LocalPath)
	if pathOk {
		return copyRemoteToLocal(storageTool, input.RemotePath, absLocalPath)
	}

	interrupt, err := DoApproval(ctx, r, "local_file", "local_file_write", argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Command approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	return copyRemoteToLocal(storageTool, input.RemotePath, input.LocalPath)
}

func copyRemoteToLocal(storageTool *account.Tool, remotePath string, localPath string) (string, error) {
	remoteStore, err := storage.GetStorage(storageTool.Type, storageTool.Parameters, storageTool.Name)
	if err != nil {
		return fmt.Sprintf("Failed to create storage client: %v", err), nil
	}

	stat, err := remoteStore.Stat(remotePath)
	if err != nil {
		return fmt.Sprintf("Failed to stat remote path: %v", err), nil
	}

	absLocalPath, err := filepath.Abs(localPath)
	if err != nil {
		return fmt.Sprintf("Invalid local path: %v", err), nil
	}

	localStore, err := storage.NewLocalStorage(filepath.Dir(absLocalPath))
	if err != nil {
		return fmt.Sprintf("Failed to create local storage client: %v", err), nil
	}

	relPath := filepath.Base(absLocalPath)

	if stat.IsDir {
		if err := storage.Copy(remoteStore, localStore, remotePath, relPath); err != nil {
			return fmt.Sprintf("Failed to copy directory: %v", err), nil
		}
		return fmt.Sprintf("Successfully copied directory %s:%s to %s", storageTool.Name, remotePath, absLocalPath), nil
	}

	if err := storage.CopyFile(remoteStore, localStore, remotePath, relPath); err != nil {
		return fmt.Sprintf("Failed to write local file: %v", err), nil
	}

	return fmt.Sprintf("Successfully copied %s:%s to %s", storageTool.Name, remotePath, absLocalPath), nil
}

func NewLocalToRemoteMoveTool() tool.InvokableTool {
	return &localToRemoteMoveTool{}
}

type localToRemoteMoveTool struct{}

func (r *localToRemoteMoveTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return localToRemoteMoveToolInfo, nil
}

type localToRemoteMoveInput struct {
	LocalPath   string `json:"local_path"`
	StorageName string `json:"storage_name"`
	RemotePath  string `json:"remote_path"`
}

func (r *localToRemoteMoveTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun local_to_remote_move.", "argumentsInJSON", argumentsInJSON)
	input := &localToRemoteMoveInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.LocalPath == "" {
		return "local_path cannot be empty", nil
	}
	if input.StorageName == "" {
		return "storage_name cannot be empty", nil
	}
	if input.RemotePath == "" {
		return "remote_path cannot be empty", nil
	}

	acc := common.CtxGetAccount(ctx).(*account.Account)
	if acc == nil {
		return "Failed to get account information", nil
	}
	storageTool := acc.GetToolByName(input.StorageName)
	if storageTool == nil {
		return fmt.Sprintf("Storage configuration not found: %s", input.StorageName), nil
	}

	absLocalPath, pathOk := utils.TaskAbsPath(ctx, input.LocalPath)
	if pathOk {
		return moveLocalToRemote(absLocalPath, storageTool, input.RemotePath)
	}

	interrupt, err := DoApproval(ctx, r, "local_file", "local_file_delete", argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Command approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	return moveLocalToRemote(input.LocalPath, storageTool, input.RemotePath)
}

func moveLocalToRemote(localPath string, storageTool *account.Tool, remotePath string) (string, error) {
	absLocalPath, err := filepath.Abs(localPath)
	if err != nil {
		return fmt.Sprintf("Invalid local path: %v", err), nil
	}

	sourceInfo, err := os.Stat(absLocalPath)
	if err != nil {
		return fmt.Sprintf("Local path does not exist: %v", err), nil
	}

	localStore, err := storage.NewLocalStorage(filepath.Dir(absLocalPath))
	if err != nil {
		return fmt.Sprintf("Failed to create local storage client: %v", err), nil
	}

	remoteStore, err := storage.GetStorage(storageTool.Type, storageTool.Parameters, storageTool.Name)
	if err != nil {
		return fmt.Sprintf("Failed to create storage client: %v", err), nil
	}

	relPath := filepath.Base(absLocalPath)

	if sourceInfo.IsDir() {
		if err := storage.Move(localStore, remoteStore, relPath, remotePath); err != nil {
			return fmt.Sprintf("Failed to move directory: %v", err), nil
		}
		return fmt.Sprintf("Successfully moved directory %s to %s:%s", absLocalPath, storageTool.Name, remotePath), nil
	}

	if err := storage.MoveFile(localStore, remoteStore, relPath, remotePath); err != nil {
		return fmt.Sprintf("Failed to move to remote storage: %v", err), nil
	}

	return fmt.Sprintf("Successfully moved %s to %s:%s", absLocalPath, storageTool.Name, remotePath), nil
}

func NewRemoteToLocalMoveTool() tool.InvokableTool {
	return &remoteToLocalMoveTool{}
}

type remoteToLocalMoveTool struct{}

func (r *remoteToLocalMoveTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return remoteToLocalMoveToolInfo, nil
}

type remoteToLocalMoveInput struct {
	StorageName string `json:"storage_name"`
	RemotePath  string `json:"remote_path"`
	LocalPath   string `json:"local_path"`
}

func (r *remoteToLocalMoveTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun remote_to_local_move.", "argumentsInJSON", argumentsInJSON)
	input := &remoteToLocalMoveInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.StorageName == "" {
		return "storage_name cannot be empty", nil
	}
	if input.RemotePath == "" {
		return "remote_path cannot be empty", nil
	}
	if input.LocalPath == "" {
		return "local_path cannot be empty", nil
	}

	acc := common.CtxGetAccount(ctx).(*account.Account)
	if acc == nil {
		return "Failed to get account information", nil
	}
	storageTool := acc.GetToolByName(input.StorageName)
	if storageTool == nil {
		return fmt.Sprintf("Storage configuration not found: %s", input.StorageName), nil
	}

	absLocalPath, pathOk := utils.TaskAbsPath(ctx, input.LocalPath)
	if pathOk {
		return moveRemoteToLocal(storageTool, input.RemotePath, absLocalPath)
	}

	interrupt, err := DoApproval(ctx, r, "remote_storage", "remote_storage_delete", argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Command approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	return moveRemoteToLocal(storageTool, input.RemotePath, input.LocalPath)
}

func moveRemoteToLocal(storageTool *account.Tool, remotePath string, localPath string) (string, error) {
	remoteStore, err := storage.GetStorage(storageTool.Type, storageTool.Parameters, storageTool.Name)
	if err != nil {
		return fmt.Sprintf("Failed to create storage client: %v", err), nil
	}

	stat, err := remoteStore.Stat(remotePath)
	if err != nil {
		return fmt.Sprintf("Failed to stat remote path: %v", err), nil
	}

	absLocalPath, err := filepath.Abs(localPath)
	if err != nil {
		return fmt.Sprintf("Invalid local path: %v", err), nil
	}

	localStore, err := storage.NewLocalStorage(filepath.Dir(absLocalPath))
	if err != nil {
		return fmt.Sprintf("Failed to create local storage client: %v", err), nil
	}

	relPath := filepath.Base(absLocalPath)

	if stat.IsDir {
		if err := storage.Move(remoteStore, localStore, remotePath, relPath); err != nil {
			return fmt.Sprintf("Failed to move directory: %v", err), nil
		}
		return fmt.Sprintf("Successfully moved directory %s:%s to %s", storageTool.Name, remotePath, absLocalPath), nil
	}

	if err := storage.MoveFile(remoteStore, localStore, remotePath, relPath); err != nil {
		return fmt.Sprintf("Failed to move to local: %v", err), nil
	}

	return fmt.Sprintf("Successfully moved %s:%s to %s", storageTool.Name, remotePath, absLocalPath), nil
}
