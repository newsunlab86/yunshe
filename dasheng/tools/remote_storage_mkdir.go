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

var remoteStorageMkdirToolInfo = &schema.ToolInfo{
	Name: "remote_storage_mkdir",
	Desc: `Create directory in remote storage
- storage_name: Storage service name (configured in user settings)
- path: Directory path to create`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"storage_name": {
			Type:     "string",
			Desc:     "Storage service name",
			Required: true,
		},
		"path": {
			Type:     "string",
			Desc:     "Directory path to create",
			Required: true,
		},
	}),
}

func NewRemoteStorageMkdirTool() tool.InvokableTool {
	return &remoteStorageMkdirTool{}
}

type remoteStorageMkdirTool struct{}

func (r *remoteStorageMkdirTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return remoteStorageMkdirToolInfo, nil
}

type remoteStorageMkdirInput struct {
	StorageName string `json:"storage_name"`
	Path        string `json:"path"`
}

func (r *remoteStorageMkdirTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun remote_storage_mkdir.", "argumentsInJSON", argumentsInJSON)
	input := &remoteStorageMkdirInput{}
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
		return fmt.Sprintf("Storage configuration not found for: %s", input.StorageName), nil
	}

	interrupt, err := DoApproval(ctx, r, "remote_storage", "remote_storage_mkdir", argumentsInJSON)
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

	return createStorageDir(store, input.Path)
}

func createStorageDir(store storage.Storage, path string) (string, error) {
	err := store.MkdirAll(path)
	if err != nil {
		return fmt.Sprintf("Failed to create directory in remote storage: %v", err), nil
	}

	return fmt.Sprintf("Directory %s created successfully", path), nil
}
