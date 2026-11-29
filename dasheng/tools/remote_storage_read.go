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
	"github.com/newsunlab86/yunshe/dasheng/utils"
	"github.com/newsunlab86/yunshe/storage"
)

var remoteStorageReadToolInfo = &schema.ToolInfo{
	Name: "remote_storage_read",
	Desc: `Read file content from remote storage
- storage_name: Storage service name (configured in user settings)
- path: File path to read from`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"storage_name": {
			Type:     "string",
			Desc:     "Storage service name",
			Required: true,
		},
		"path": {
			Type:     "string",
			Desc:     "File path to read from",
			Required: true,
		},
	}),
}

func NewRemoteStorageReadTool() tool.InvokableTool {
	return &remoteStorageReadTool{}
}

type remoteStorageReadTool struct{}

func (r *remoteStorageReadTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return remoteStorageReadToolInfo, nil
}

type remoteStorageReadInput struct {
	StorageName string `json:"storage_name"`
	Path        string `json:"path"`
}

func (r *remoteStorageReadTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun remote_storage_read.", "argumentsInJSON", argumentsInJSON)
	input := &remoteStorageReadInput{}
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

	store, err := storage.GetStorage(storageTool.Type, storageTool.Parameters, storageTool.Name)
	if err != nil {
		return fmt.Sprintf("Failed to create storage client: %v", err), nil
	}

	return readStorageFile(store, input.Path)
}

func readStorageFile(store storage.Storage, path string) (string, error) {
	reader, err := store.ReadFile(path)
	if err != nil {
		return fmt.Sprintf("Failed to read file content: %v", err), nil
	}
	defer reader.Close()

	content := make([]byte, 1024*100) // max read 100KB
	n, err := reader.Read(content)
	if err != nil && err.Error() != "EOF" {
		return fmt.Sprintf("Failed to read file content: %v", err), nil
	}

	if utils.IsBinaryFile(content[:n]) {
		return fmt.Sprintf("File: %s\n[Only text content can be displayed]", path), nil
	}

	result := fmt.Sprintf("File: %s\n", path)
	result += "----------------------------------------\n"
	result += string(content[:n])

	if n == 1024*100 {
		result += "\n...(Only show first 100KB of file content)"
	}

	return result, nil
}
