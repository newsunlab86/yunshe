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

var localFileReadToolInfo = &schema.ToolInfo{
	Name: "local_file_read",
	Desc: `Read local file content (text files only)
- path: File path to read (relative to task directory, or absolute path for external resources)

Note: Relative paths are resolved to Workspace/tasks/{task-id}/path
Absolute paths are treated as external resources and read directly`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"path": {
			Type:     "string",
			Desc:     "File path to read (relative or absolute)",
			Required: true,
		},
	}),
}

func NewLocalFileReadTool() tool.InvokableTool {
	return &localFileReadTool{}
}

type localFileReadTool struct{}

func (r *localFileReadTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return localFileReadToolInfo, nil
}

type localFileReadInput struct {
	Path string `json:"path"`
}

func (r *localFileReadTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun local_file_read.", "argumentsInJSON", argumentsInJSON)
	input := &localFileReadInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.Path == "" {
		return "path cannot be empty", nil
	}

	return readLocalFile(input.Path)
}

func readLocalFile(path string) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Sprintf("Invalid file path: %v", err), nil
	}

	file, err := os.Open(absPath)
	if err != nil {
		return fmt.Sprintf("Failed to open file: %v", err), nil
	}
	defer file.Close()

	content := make([]byte, 1024*100)
	n, err := file.Read(content)
	if err != nil && err.Error() != "EOF" {
		return fmt.Sprintf("Failed to read file content: %v", err), nil
	}

	if utils.IsBinaryFile(content[:n]) {
		return fmt.Sprintf("File: %s\n[Only text content can be displayed]", absPath), nil
	}

	result := fmt.Sprintf("File: %s\n", absPath)
	result += "----------------------------------------\n"
	result += string(content[:n])

	if n == 1024*100 {
		result += "\n...(Only show first 100KB of file content)"
	}

	return result, nil
}
