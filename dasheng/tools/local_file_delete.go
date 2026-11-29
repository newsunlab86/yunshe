package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/dasheng/utils"
)

var localFileDeleteToolInfo = &schema.ToolInfo{
	Name: "local_file_delete",
	Desc: `Delete local files or directories
- path: File or directory path to delete (relative to task directory, or absolute path for external resources)

Note: Relative paths are resolved to Workspace/tasks/{task-id}/path
Absolute paths are treated as external resources`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"path": {
			Type:     "string",
			Desc:     "File or directory path to delete (relative or absolute)",
			Required: true,
		},
	}),
}

func NewLocalFileDeleteTool() tool.InvokableTool {
	return &localFileDeleteTool{}
}

type localFileDeleteTool struct{}

func (r *localFileDeleteTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return localFileDeleteToolInfo, nil
}

type localFileDeleteInput struct {
	Path string `json:"path"`
}

func (r *localFileDeleteTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun local_file_delete.", "argumentsInJSON", argumentsInJSON)
	input := &localFileDeleteInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.Path == "" {
		return "path cannot be empty", nil
	}

	absPath, ok := utils.TaskAbsPath(ctx, input.Path)
	if ok {
		return deleteLocalFile(absPath)
	}

	interrupt, err := DoApproval(ctx, r, "local_file", "local_file_delete", argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Command approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	return deleteLocalFile(input.Path)
}

func deleteLocalFile(path string) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Sprintf("Invalid path: %v", err), nil
	}

	if _, err := os.Stat(absPath); os.IsNotExist(err) {
		return fmt.Sprintf("File or directory does not exist: %s", absPath), nil
	}

	err = os.RemoveAll(absPath)
	if err != nil {
		return fmt.Sprintf("Failed to delete: %v", err), nil
	}

	return fmt.Sprintf("Successfully deleted: %s", absPath), nil
}
