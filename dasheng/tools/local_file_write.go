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

var localFileWriteToolInfo = &schema.ToolInfo{
	Name: "local_file_write",
	Desc: `Write content to local file or create a new file if it does not exist.
- path: File path to write (relative to task directory, or absolute path for external resources)
- content: Content to write to file

Note: Relative paths are resolved to Workspace/tasks/{task-id}/path
Absolute paths are treated as external resources and written directly`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"path": {
			Type:     "string",
			Desc:     "File path to write (relative or absolute)",
			Required: true,
		},
		"content": {
			Type:     "string",
			Desc:     "Content to write",
			Required: true,
		},
	}),
}

func NewLocalFileWriteTool() tool.InvokableTool {
	return &localFileWriteTool{}
}

type localFileWriteTool struct{}

func (r *localFileWriteTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return localFileWriteToolInfo, nil
}

type localFileWriteInput struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func (r *localFileWriteTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun local_file_write.", "argumentsInJSON", argumentsInJSON)
	input := &localFileWriteInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.Path == "" {
		return "path cannot be empty", nil
	}

	absPath, ok := utils.TaskAbsPath(ctx, input.Path)
	if ok {
		return writeFile(absPath, input.Content)
	}

	interrupt, err := DoApproval(ctx, r, "local_file", "local_file_write", argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Command approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	return writeFile(absPath, input.Content)
}

func writeFile(path, content string) (string, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Sprintf("Failed to create directory: %v", err), nil
	}

	err := os.WriteFile(path, []byte(content), 0644)
	if err != nil {
		return fmt.Sprintf("Failed to write file: %v", err), nil
	}

	return fmt.Sprintf("File %s written successfully", path), nil
}
