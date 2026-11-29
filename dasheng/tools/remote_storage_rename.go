package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"path"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/storage"
)

var remoteStorageRenameToolInfo = &schema.ToolInfo{
	Name: "remote_storage_rename",
	Desc: `Rename files/directories in remote storage.
This tool reuses the move functionality to rename files or directories.
- storage_name: Storage service name (configured in user settings)
- file_path: File or directory path to rename
- new_name: New name for the file or directory (without path)`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"storage_name": {
			Type:     "string",
			Desc:     "Storage service name",
			Required: true,
		},
		"file_path": {
			Type:     "string",
			Desc:     "File or directory path to rename",
			Required: true,
		},
		"new_name": {
			Type:     "string",
			Desc:     "New name for the file or directory (without path)",
			Required: true,
		},
	}),
}

func NewRemoteStorageRenameTool() tool.InvokableTool {
	return &remoteStorageRenameTool{}
}

type remoteStorageRenameTool struct{}

func (r *remoteStorageRenameTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return remoteStorageRenameToolInfo, nil
}

type remoteStorageRenameInput struct {
	StorageName string `json:"storage_name"`
	FilePath    string `json:"file_path"`
	NewName     string `json:"new_name"`
}

func (r *remoteStorageRenameTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun remote_storage_rename.", "argumentsInJSON", argumentsInJSON)
	input := &remoteStorageRenameInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.StorageName == "" {
		return "storage_name cannot be empty", nil
	}
	if input.FilePath == "" {
		return "file_path cannot be empty", nil
	}
	if input.NewName == "" {
		return "new_name cannot be empty", nil
	}

	acc := common.CtxGetAccount(ctx).(*account.Account)
	if acc == nil {
		return "Failed to get account information", nil
	}
	storageTool := acc.GetToolByName(input.StorageName)
	if storageTool == nil {
		return fmt.Sprintf("Storage configuration not found: %s", input.StorageName), nil
	}

	store, err := storage.GetStorage(storageTool.Type, storageTool.Parameters, storageTool.Name)
	if err != nil {
		return fmt.Sprintf("Failed to create storage client: %v", err), nil
	}

	dir := path.Dir(input.FilePath)
	newPath := path.Join(dir, input.NewName)

	return renameStorageFile(store, input.FilePath, newPath)
}

func renameStorageFile(store storage.Storage, filePath, newPath string) (string, error) {
	stat, err := store.Stat(filePath)
	if err != nil {
		return fmt.Sprintf("Failed to stat source path: %v", err), nil
	}

	if stat.IsDir {
		err = store.Move(filePath, newPath)
	} else {
		err = store.MoveFile(filePath, newPath)
	}

	if err != nil {
		return fmt.Sprintf("Failed to rename: %v", err), nil
	}

	return fmt.Sprintf("Successfully renamed %s to %s", filePath, newPath), nil
}
