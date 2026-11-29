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

var localFileMoveToolInfo = &schema.ToolInfo{
	Name: "local_file_move",
	Desc: `Move or rename local files or directories
- source_path: Source file or directory path (relative to task directory, or absolute path for external resources)
- dest_path: Destination file or directory path (relative or absolute)

Note: Relative paths are resolved to Workspace/tasks/{task-id}/path
Absolute paths are treated as external resources`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"source_path": {
			Type:     "string",
			Desc:     "Source file or directory path (relative or absolute)",
			Required: true,
		},
		"dest_path": {
			Type:     "string",
			Desc:     "Destination file or directory path (relative or absolute)",
			Required: true,
		},
	}),
}

func NewLocalFileMoveTool() tool.InvokableTool {
	return &localFileMoveTool{}
}

type localFileMoveTool struct{}

func (r *localFileMoveTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return localFileMoveToolInfo, nil
}

type localFileMoveInput struct {
	SourcePath string `json:"source_path"`
	DestPath   string `json:"dest_path"`
}

func (r *localFileMoveTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun local_file_move.", "argumentsInJSON", argumentsInJSON)
	input := &localFileMoveInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.SourcePath == "" {
		return "source_path cannot be empty", nil
	}
	if input.DestPath == "" {
		return "dest_path cannot be empty", nil
	}

	absSourcePath, sourceOk := utils.TaskAbsPath(ctx, input.SourcePath)
	absDestPath, destOk := utils.TaskAbsPath(ctx, input.DestPath)

	if sourceOk && destOk {
		return moveLocalFile(absSourcePath, absDestPath)
	}

	interrupt, err := DoApproval(ctx, r, "local_file", "local_file_move", argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Command approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	return moveLocalFile(input.SourcePath, input.DestPath)
}

func moveLocalFile(sourcePath, destPath string) (string, error) {
	absSourcePath, err := filepath.Abs(sourcePath)
	if err != nil {
		return fmt.Sprintf("Invalid source path: %v", err), nil
	}

	absDestPath, err := filepath.Abs(destPath)
	if err != nil {
		return fmt.Sprintf("Invalid destination path: %v", err), nil
	}

	if _, err := os.Stat(absSourcePath); os.IsNotExist(err) {
		return fmt.Sprintf("Source path does not exist: %s", absSourcePath), nil
	}

	destDir := filepath.Dir(absDestPath)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Sprintf("Failed to create destination directory: %v", err), nil
	}

	err = os.Rename(absSourcePath, absDestPath)
	if err != nil {
		return fmt.Sprintf("Failed to move: %v", err), nil
	}

	return fmt.Sprintf("Successfully moved %s to %s", absSourcePath, absDestPath), nil
}
