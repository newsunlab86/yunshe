package tools

import (
	"context"
	"fmt"
	"os"

	"github.com/cloudwego/eino-ext/components/tool/commandline"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	jsoniter "github.com/json-iterator/go"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/dasheng/utils"
)

var toolPythonReaderInfo = &schema.ToolInfo{
	Name: "python_reader",
	Desc: `Read an EXISTING Python script file. Use this tool when you need to READ the content of a Python script.
The script must be located in the scripts directory of the current task.`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"filename": {
			Type: "string",
			Desc: "The filename of the Python script to read. " +
				"Can be just the filename (e.g., 'main.py') or a relative path within scripts directory (e.g., 'utils/helper.py').",
			Required: true,
		},
	}),
}

func NewPythonReaderTool(op commandline.Operator) tool.InvokableTool {
	return &pythonReaderTool{op: op}
}

type pythonReaderTool struct {
	op commandline.Operator
}

func (p *pythonReaderTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return toolPythonReaderInfo, nil
}

func (p *pythonReaderTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun python_reader.", "argumentsInJSON", argumentsInJSON)

	var input struct {
		Filename string `json:"filename"`
	}

	err := jsoniter.Unmarshal([]byte(argumentsInJSON), &input)
	if err != nil {
		return "", fmt.Errorf("failed to parse arguments: %v", err)
	}

	if input.Filename == "" {
		return "", fmt.Errorf("filename is required for python_reader tool")
	}

	filePath, ok := utils.ScriptPath(ctx, input.Filename)
	if !ok {
		return fmt.Sprintf("Parse script path failed, filename=%s", input.Filename), nil
	}

	content, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Sprintf("Script file not found: %s", filePath), nil
		}
		return "", fmt.Errorf("failed to read file: %v", err)
	}

	return fmt.Sprintf("Script: %s\n\n%s", filePath, string(content)), nil
}
