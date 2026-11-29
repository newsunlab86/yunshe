package tools

import (
	"bytes"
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

var remoteStorageWriterToolInfo = &schema.ToolInfo{
	Name: "remote_storage_write",
	Desc: `Write content to remote storage file or create a new file if it does not exist.
- storage_name: Storage service name (configured in user settings)
- path: File path to write to
- content: Content to write to file`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"storage_name": {
			Type:     "string",
			Desc:     "Storage service name",
			Required: true,
		},
		"path": {
			Type:     "string",
			Desc:     "File path to write to",
			Required: true,
		},
		"content": {
			Type:     "string",
			Desc:     "Content to write",
			Required: true,
		},
	}),
}

func NewRemoteStorageWriterTool() tool.InvokableTool {
	return &remoteStorageWriterTool{}
}

type remoteStorageWriterTool struct{}

func (r *remoteStorageWriterTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return remoteStorageWriterToolInfo, nil
}

type remoteStorageWriterInput struct {
	StorageName string `json:"storage_name"`
	Path        string `json:"path"`
	Content     string `json:"content"`
}

func (r *remoteStorageWriterTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun remote_storage_write.", "argumentsInJSON", argumentsInJSON)
	input := &remoteStorageWriterInput{}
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

	interrupt, err := DoApproval(ctx, r, "remote_storage", "remote_storage_write", argumentsInJSON)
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

	return writeStorageFile(store, input.Path, input.Content)
}

func writeStorageFile(store storage.Storage, path, content string) (string, error) {
	reader := bytes.NewReader([]byte(content))
	err := store.WriteFile(path, reader)
	if err != nil {
		return fmt.Sprintf("Failed to write file: %v", err), nil
	}

	return fmt.Sprintf("File %s written successfully", path), nil
}
