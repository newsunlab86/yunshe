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

var remoteStorageListToolInfo = &schema.ToolInfo{
	Name: "remote_storage_list",
	Desc: `List files in remote storage
- storage_name: Storage service name (configured in user settings)
- path: Directory path (optional, default is root directory)`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"storage_name": {
			Type:     "string",
			Desc:     "Storage service name",
			Required: true,
		},
		"path": {
			Type:     "string",
			Desc:     "Directory path",
			Required: false,
		},
	}),
}

func NewRemoteStorageListTool() tool.InvokableTool {
	return &remoteStorageListTool{}
}

type remoteStorageListTool struct{}

func (r *remoteStorageListTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return remoteStorageListToolInfo, nil
}

type remoteStorageListInput struct {
	StorageName string `json:"storage_name"`
	Path        string `json:"path"`
}

func (r *remoteStorageListTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun remote_storage_list.", "argumentsInJSON", argumentsInJSON)
	input := &remoteStorageListInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.StorageName == "" {
		return "storage_name cannot be empty", nil
	}

	if input.Path == "/" {
		input.Path = ""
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

	return listStorageFiles(store, input.Path)
}

func listStorageFiles(store storage.Storage, path string) (string, error) {
	result, err := store.List(path, 1, 100)
	if err != nil {
		return fmt.Sprintf("Failed to list files in storage: %v", err), nil
	}

	if len(result.List) == 0 {
		return fmt.Sprintf("Directory %s is empty", path), nil
	}

	output := fmt.Sprintf("Directory: %s\n", path)
	output += "Name\tType\tSize\tModified Time\n"
	output += "----------------------------------------\n"

	for _, file := range result.List {
		fileType := "File"
		if file.IsDir {
			fileType = "Directory"
		}

		sizeStr := fmt.Sprintf("%d", file.Size)
		if file.Size > 1024*1024 {
			sizeStr = fmt.Sprintf("%.2fM", float64(file.Size)/1024/1024)
		} else if file.Size > 1024 {
			sizeStr = fmt.Sprintf("%.2fK", float64(file.Size)/1024)
		}

		output += fmt.Sprintf("%s\t%s\t%s\t%s\n", file.Name, fileType, sizeStr, file.ModTime)
	}

	output += fmt.Sprintf("\nTotal: %d files", len(result.List))
	return output, nil
}
