package tools

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/cloudwego/eino-ext/components/tool/commandline"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	jsoniter "github.com/json-iterator/go"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/dasheng/utils"
)

var toolPythonWriterInfo = &schema.ToolInfo{
	Name: "python_writer",
	Desc: `Write Python code to a file and execute it. Use this tool when you need to CREATE NEW Python scripts.
The script will be saved to the current task directory and then executed.`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"code": {
			Type: "string",
			Desc: "Python code to be executed. " +
				"The code MUST be enclosed in a Markdown code block starting with ```python and ending with ```. " +
				"CRITICAL: The code within the block must be a raw, multi-line string with real newlines. " +
				"It MUST NOT be a JSON-escaped string containing literal '\\n' or '\\\"' sequences. " +
				"The code must be ready for direct execution without any unescaping. " +
				"Do not generate code comments.",
			Required: true,
		},
		"filename": {
			Type: "string",
			Desc: "Optional filename for the script. Default is 'main.py'. " +
				"Use 'main.py' for the primary script (will be overwritten on each call). " +
				"Use descriptive names like 'data_processor.py', 'utils.py' for auxiliary scripts.",
			Required: false,
		},
	}),
}

func NewPythonWriterTool(op commandline.Operator) tool.InvokableTool {
	return &pythonWriterTool{op: op}
}

type pythonWriterTool struct {
	op commandline.Operator
}

func (p *pythonWriterTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return toolPythonWriterInfo, nil
}

func (p *pythonWriterTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun python_writer.")

	code := tryExtractCodeSnippet(argumentsInJSON)
	if code == "" {
		return "", fmt.Errorf("python code is empty, original=%s", argumentsInJSON)
	}

	var input struct {
		Code     string `json:"code"`
		Filename string `json:"filename"`
	}

	err := jsoniter.Unmarshal([]byte(argumentsInJSON), &input)
	if err != nil {
		input.Code = code
	}

	filename := input.Filename
	if filename == "" {
		filename = "main.py"
	}

	acc := common.CtxGetAccount(ctx).(*account.Account)
	if acc == nil {
		return "", fmt.Errorf("account not found")
	}

	filePath, ok := utils.ScriptPath(ctx, filename)
	if !ok {
		return fmt.Sprintf("Parse script path failed, filename=%s", filename), nil
	}
	if ret, err := writeFile(filePath, code); err != nil {
		return fmt.Sprintf("Write python script file, result %s", ret), nil
	}

	// Execute the script
	output, err := executePythonScript(ctx, filePath)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("Script: %s\n\n%s", filePath, output), nil
}

func tryExtractCodeSnippet(res string) string {
	var input struct {
		Code string `json:"code"`
	}

	var codeToProcess string
	err := jsoniter.Unmarshal([]byte(res), &input)
	if err != nil {
		codeToProcess = res
	} else {
		codeToProcess = input.Code
	}

	rawCode := extractCodeSnippet(codeToProcess)
	unescapedCode := strings.NewReplacer(
		"\\\\", "\\",
		"\\n", "\n",
		"\\r", "\r",
		"\\t", "\t",
		"\\\"", "\"",
		"\\'", "'",
	).Replace(rawCode)

	return unescapedCode
}

func extractCodeSnippet(res string) string {
	codePattern := regexp.MustCompile("(?s)```python\\s*(.*?)\\s*```")
	codeMatch := codePattern.FindStringSubmatch(res)

	if len(codeMatch) > 1 {
		return strings.TrimSpace(codeMatch[1])
	} else {
		fallbackPattern := regexp.MustCompile("(?s)```\\s*(.*?)\\s*```")
		fallbackMatch := fallbackPattern.FindStringSubmatch(res)
		if len(fallbackMatch) > 1 {
			return strings.TrimSpace(fallbackMatch[1])
		} else {
			return strings.TrimSpace(res)
		}
	}
}
