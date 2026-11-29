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

var remoteStorageDeleteToolInfo = &schema.ToolInfo{
	Name: "remote_storage_delete",
	Desc: `Delete files or directories in remote storage
Parameter description:
- storage_name: Storage service name (configured in user settings)
- path: File or directory path`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"storage_name": {
			Type:     "string",
			Desc:     "Storage service name",
			Required: true,
		},
		"path": {
			Type:     "string",
			Desc:     "File or directory path",
			Required: true,
		},
	}),
}

func NewRemoteStorageDeleteTool() tool.InvokableTool {
	return &remoteStorageDeleteTool{}
}

type remoteStorageDeleteTool struct{}

func (r *remoteStorageDeleteTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return remoteStorageDeleteToolInfo, nil
}

type remoteStorageDeleteInput struct {
	StorageName string `json:"storage_name"`
	Path        string `json:"path"`
}

func (r *remoteStorageDeleteTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun remote_storage_delete.", "argumentsInJSON", argumentsInJSON)
	input := &remoteStorageDeleteInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.StorageName == "" {
		return "storage_name cannot be empty", nil
	}
	if input.Path == "" {
		return "path cannot be empty", nil
	}

	acc := common.CtxGetAccount(ctx).(*account.Account)
	if acc == nil {
		return "Failed to get account information", nil
	}
	storageTool := acc.GetToolByName(input.StorageName)
	if storageTool == nil {
		return fmt.Sprintf("Storage configuration not found: %s", input.StorageName), nil
	}

	interrupt, err := DoApproval(ctx, r, "remote_storage", "remote_storage_delete", argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Command approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	store, err := storage.GetStorage(storageTool.Type, storageTool.Parameters, storageTool.Name)
	if err != nil {
		return fmt.Sprintf("Failed to create storage client: %v", err), nil
	}

	return deleteStorageFile(store, input.Path)
}

func deleteStorageFile(store storage.Storage, path string) (string, error) {
	err := store.Delete(path)
	if err != nil {
		return fmt.Sprintf("Failed to delete file: %v", err), nil
	}

	return fmt.Sprintf("File %s deleted successfully", path), nil
}
