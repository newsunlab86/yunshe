package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/dasheng/utils"
)

var localFileCopyToolInfo = &schema.ToolInfo{
	Name: "local_file_copy",
	Desc: `Copy local files or directories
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

func NewLocalFileCopyTool() tool.InvokableTool {
	return &localFileCopyTool{}
}

type localFileCopyTool struct{}

func (r *localFileCopyTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return localFileCopyToolInfo, nil
}

type localFileCopyInput struct {
	SourcePath string `json:"source_path"`
	DestPath   string `json:"dest_path"`
}

func (r *localFileCopyTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun local_file_copy.", "argumentsInJSON", argumentsInJSON)
	input := &localFileCopyInput{}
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
		return copyLocalFile(absSourcePath, absDestPath)
	}

	interrupt, err := DoApproval(ctx, r, "local_file", "local_file_copy", argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Command approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	return copyLocalFile(input.SourcePath, input.DestPath)
}

func copyLocalFile(sourcePath, destPath string) (string, error) {
	absSourcePath, err := filepath.Abs(sourcePath)
	if err != nil {
		return fmt.Sprintf("Invalid source path: %v", err), nil
	}

	absDestPath, err := filepath.Abs(destPath)
	if err != nil {
		return fmt.Sprintf("Invalid destination path: %v", err), nil
	}

	sourceInfo, err := os.Stat(absSourcePath)
	if err != nil {
		return fmt.Sprintf("Source path does not exist: %v", err), nil
	}

	if sourceInfo.IsDir() {
		err = copyDir(absSourcePath, absDestPath)
	} else {
		err = copyFile(absSourcePath, absDestPath)
	}

	if err != nil {
		return fmt.Sprintf("Failed to copy: %v", err), nil
	}

	return fmt.Sprintf("Successfully copied %s to %s", absSourcePath, absDestPath), nil
}

func copyFile(sourcePath, destPath string) error {
	srcFile, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	destDir := filepath.Dir(destPath)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return err
	}

	destFile, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer destFile.Close()

	_, err = io.Copy(destFile, srcFile)
	return err
}

func copyDir(sourcePath, destPath string) error {
	if err := os.MkdirAll(destPath, 0755); err != nil {
		return err
	}

	entries, err := os.ReadDir(sourcePath)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		srcPath := filepath.Join(sourcePath, entry.Name())
		destPath := filepath.Join(destPath, entry.Name())

		if entry.IsDir() {
			if err := copyDir(srcPath, destPath); err != nil {
				return err
			}
		} else {
			if err := copyFile(srcPath, destPath); err != nil {
				return err
			}
		}
	}

	return nil
}
