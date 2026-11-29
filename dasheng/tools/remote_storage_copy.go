package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/storage"
)

var remoteStorageCopyToolInfo = &schema.ToolInfo{
	Name: "remote_storage_copy",
	Desc: `Copy files/directories in remote storage.
Automatically detects if source is a file or directory and calls the appropriate storage interface.
- source_storage: Storage service name (configured in user settings)
- dest_storage: Storage service name (configured in user settings)
- source_path: Source file or directory path
- dest_path: Destination file or directory path`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"source_storage": {
			Type:     "string",
			Desc:     "Storage service name",
			Required: true,
		},
		"dest_storage": {
			Type:     "string",
			Desc:     "Storage service name",
			Required: true,
		},
		"source_path": {
			Type:     "string",
			Desc:     "Source file or directory path",
			Required: true,
		},
		"dest_path": {
			Type:     "string",
			Desc:     "Destination file or directory path",
			Required: true,
		},
	}),
}

func NewRemoteStorageCopyTool() tool.InvokableTool {
	return &remoteStorageCopyTool{}
}

type remoteStorageCopyTool struct{}

func (r *remoteStorageCopyTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return remoteStorageCopyToolInfo, nil
}

type remoteStorageCopyInput struct {
	SourceStorage string `json:"source_storage"`
	DestStorage   string `json:"dest_storage"`
	SourcePath    string `json:"source_path"`
	DestPath      string `json:"dest_path"`
}

func (r *remoteStorageCopyTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun remote_storage_copy.", "argumentsInJSON", argumentsInJSON)
	input := &remoteStorageCopyInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.SourceStorage == "" {
		return "source_storage cannot be empty", nil
	}
	if input.DestStorage == "" {
		return "dest_storage cannot be empty", nil
	}
	if input.SourcePath == "" {
		return "source_path cannot be empty", nil
	}
	if input.DestPath == "" {
		return "dest_path cannot be empty", nil
	}

	acc := common.CtxGetAccount(ctx).(*account.Account)
	if acc == nil {
		return "Failed to get account information", nil
	}
	sourceTool := acc.GetToolByName(input.SourceStorage)
	if sourceTool == nil {
		return fmt.Sprintf("Storage configuration not found: %s", input.SourceStorage), nil
	}
	destTool := acc.GetToolByName(input.DestStorage)
	if destTool == nil {
		return fmt.Sprintf("Storage configuration not found: %s", input.DestStorage), nil
	}

	interrupt, err := DoApproval(ctx, r, "remote_storage", "remote_storage_copy", argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Command approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	srcStore, err := storage.GetStorage(sourceTool.Type, sourceTool.Parameters, sourceTool.Name)
	if err != nil {
		return fmt.Sprintf("Failed to create source storage client: %v", err), nil
	}
	if input.SourceStorage == input.DestStorage {
		return copyStorageFile(srcStore, srcStore, input.SourcePath, input.DestPath)
	}
	destStore, err := storage.GetStorage(destTool.Type, destTool.Parameters, destTool.Name)
	if err != nil {
		return fmt.Sprintf("Failed to create destination storage client: %v", err), nil
	}

	return copyStorageFile(srcStore, destStore, input.SourcePath, input.DestPath)
}

func copyStorageFile(srcStore, destStore storage.Storage, sourcePath, destPath string) (string, error) {
	stat, err := srcStore.Stat(sourcePath)
	if err != nil {
		return fmt.Sprintf("Failed to stat source path: %v", err), nil
	}

	if stat.IsDir {
		if srcStore == destStore {
			err = srcStore.Copy(sourcePath, destPath)
		} else {
			err = storage.Copy(srcStore, destStore, sourcePath, destPath)
		}
	} else {
		if srcStore == destStore {
			err = srcStore.CopyFile(sourcePath, destPath)
		} else {
			err = storage.CopyFile(srcStore, destStore, sourcePath, destPath)
		}
	}

	if err != nil {
		return fmt.Sprintf("Failed to copy: %v", err), nil
	}

	return fmt.Sprintf("Successfully copied %s to %s", sourcePath, destPath), nil
}
