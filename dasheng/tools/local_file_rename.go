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

var localFileRenameToolInfo = &schema.ToolInfo{
	Name: "local_file_rename",
	Desc: `Rename local files or directories
- file_path: File or directory path to rename (relative to task directory, or absolute path for external resources)
- new_name: New name for the file or directory (without path)

Note: Relative paths are resolved to Workspace/tasks/{task-id}/path
Absolute paths are treated as external resources`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"file_path": {
			Type:     "string",
			Desc:     "File or directory path to rename (relative or absolute)",
			Required: true,
		},
		"new_name": {
			Type:     "string",
			Desc:     "New name for the file or directory (without path)",
			Required: true,
		},
	}),
}

func NewLocalFileRenameTool() tool.InvokableTool {
	return &localFileRenameTool{}
}

type localFileRenameTool struct{}

func (r *localFileRenameTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return localFileRenameToolInfo, nil
}

type localFileRenameInput struct {
	FilePath string `json:"file_path"`
	NewName  string `json:"new_name"`
}

func (r *localFileRenameTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun local_file_rename.", "argumentsInJSON", argumentsInJSON)
	input := &localFileRenameInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.FilePath == "" {
		return "file_path cannot be empty", nil
	}
	if input.NewName == "" {
		return "new_name cannot be empty", nil
	}

	absFilePath, pathOk := utils.TaskAbsPath(ctx, input.FilePath)

	if pathOk {
		return renameLocalFile(absFilePath, input.NewName)
	}

	interrupt, err := DoApproval(ctx, r, "local_file", "local_file_rename", argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Command approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	return renameLocalFile(input.FilePath, input.NewName)
}

func renameLocalFile(filePath, newName string) (string, error) {
	absFilePath, err := filepath.Abs(filePath)
	if err != nil {
		return fmt.Sprintf("Invalid file path: %v", err), nil
	}

	if _, err := os.Stat(absFilePath); os.IsNotExist(err) {
		return fmt.Sprintf("File or directory does not exist: %s", absFilePath), nil
	}

	dir := filepath.Dir(absFilePath)
	newPath := filepath.Join(dir, newName)

	err = os.Rename(absFilePath, newPath)
	if err != nil {
		return fmt.Sprintf("Failed to rename: %v", err), nil
	}

	return fmt.Sprintf("Successfully renamed %s to %s", absFilePath, newPath), nil
}
