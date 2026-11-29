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
)

var localFileListToolInfo = &schema.ToolInfo{
	Name: "local_file_list",
	Desc: `List files in local directory
- path: Directory path (relative to task directory, or absolute path for external resources)

Note: Relative paths are resolved to Workspace/tasks/{task-id}/path
Absolute paths are treated as external resources`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"path": {
			Type:     "string",
			Desc:     "Directory path (relative or absolute)",
			Required: false,
		},
	}),
}

func NewLocalFileListTool() tool.InvokableTool {
	return &localFileListTool{}
}

type localFileListTool struct{}

func (r *localFileListTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return localFileListToolInfo, nil
}

type localFileListInput struct {
	Path string `json:"path"`
}

func (r *localFileListTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun local_file_list.", "argumentsInJSON", argumentsInJSON)
	input := &localFileListInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.Path == "" {
		input.Path = "."
	}

	return listLocalFiles(input.Path)
}

func listLocalFiles(path string) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Sprintf("Invalid directory path: %v", err), nil
	}

	entries, err := os.ReadDir(absPath)
	if err != nil {
		return fmt.Sprintf("Failed to read directory: %v", err), nil
	}

	if len(entries) == 0 {
		return fmt.Sprintf("Directory %s is empty", absPath), nil
	}

	output := fmt.Sprintf("Directory: %s\n", absPath)
	output += "Name\tType\tSize\tModified Time\n"
	output += "----------------------------------------\n"

	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}

		fileType := "File"
		if entry.IsDir() {
			fileType = "Directory"
		}

		sizeStr := fmt.Sprintf("%d", info.Size())
		if info.Size() > 1024*1024 {
			sizeStr = fmt.Sprintf("%.2fM", float64(info.Size())/1024/1024)
		} else if info.Size() > 1024 {
			sizeStr = fmt.Sprintf("%.2fK", float64(info.Size())/1024)
		}

		modTime := info.ModTime().Format("2006-01-02 15:04:05")
		output += fmt.Sprintf("%s\t%s\t%s\t%s\n", entry.Name(), fileType, sizeStr, modTime)
	}

	output += fmt.Sprintf("\nTotal: %d files", len(entries))
	output += "\nNOTE: This is a single-level listing. DO NOT recursively list subdirectories."

	return output, nil
}
