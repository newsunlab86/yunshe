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

var localMkdirToolInfo = &schema.ToolInfo{
	Name: "local_mkdir",
	Desc: `Create local directory
- path: Directory path to create (relative to task directory, or absolute path for external resources)

Note: Relative paths are resolved to Workspace/tasks/{task-id}/path
Absolute paths are treated as external resources`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"path": {
			Type:     "string",
			Desc:     "Directory path to create (relative or absolute)",
			Required: true,
		},
	}),
}

func NewLocalFileMkdirTool() tool.InvokableTool {
	return &localMkdirTool{}
}

type localMkdirTool struct{}

func (r *localMkdirTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return localMkdirToolInfo, nil
}

type localMkdirInput struct {
	Path string `json:"path"`
}

func (r *localMkdirTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun local_mkdir.", "argumentsInJSON", argumentsInJSON)
	input := &localMkdirInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.Path == "" {
		return "path cannot be empty", nil
	}

	absPath, ok := utils.TaskAbsPath(ctx, input.Path)
	if ok {
		return createLocalDir(absPath)
	}

	interrupt, err := DoApproval(ctx, r, "local_file", "local_file_write", argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Command approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	return createLocalDir(input.Path)
}

func createLocalDir(path string) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Sprintf("Invalid directory path: %v", err), nil
	}

	if _, err := os.Stat(absPath); err == nil {
		return fmt.Sprintf("Directory already exists: %s", absPath), nil
	}

	err = os.MkdirAll(absPath, 0755)
	if err != nil {
		return fmt.Sprintf("Failed to create directory: %v", err), nil
	}

	return fmt.Sprintf("Directory %s created successfully", absPath), nil
}
