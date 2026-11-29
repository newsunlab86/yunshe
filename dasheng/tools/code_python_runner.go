package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/cloudwego/eino-ext/components/tool/commandline"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	jsoniter "github.com/json-iterator/go"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/dasheng/utils"
)

var toolPythonRunnerInfo = &schema.ToolInfo{
	Name: "python_runner",
	Desc: `Execute an EXISTING Python script file. Use this tool when user asks to run a script that already exists.
The tool will search for the script in the workspace directory, task directories, and subdirectories.`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"filename": {
			Type: "string",
			Desc: "The filename of the existing Python script to run. " +
				"Can be just the filename (e.g., 'dir_size.py') or a relative path (e.g., 'tasks/my_task/dir_size.py'). " +
				"The tool will search for the file in the workspace directory, task directories, and subdirectories.",
			Required: true,
		},
	}),
}

func NewPythonRunnerTool(op commandline.Operator) tool.InvokableTool {
	return &pythonRunnerTool{op: op}
}

type pythonRunnerTool struct {
	op commandline.Operator
}

func (p *pythonRunnerTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return toolPythonRunnerInfo, nil
}

func (p *pythonRunnerTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun python_runner.", "argumentsInJSON", argumentsInJSON)

	var input struct {
		Filename string `json:"filename"`
	}

	err := jsoniter.Unmarshal([]byte(argumentsInJSON), &input)
	if err != nil {
		return "", fmt.Errorf("failed to parse arguments: %v", err)
	}

	if input.Filename == "" {
		return "", fmt.Errorf("filename is required for python_runner tool")
	}

	acc := common.CtxGetAccount(ctx).(*account.Account)
	if acc == nil {
		return "", fmt.Errorf("account not found")
	}

	taskPath, ok := utils.ScriptPath(ctx, input.Filename)
	if !ok {
		return "", fmt.Errorf("Python script only can run in task directory, path: %s", taskPath)
	}

	if _, err := os.Stat(taskPath); os.IsNotExist(err) {
		taskDir, ok := utils.TaskRootPath(ctx)
		if !ok {
			return fmt.Sprintf("Parse script path failed, filename=%s", input.Filename), nil
		}
		foundPath, searchErr := searchFileInDir(taskDir, input.Filename)
		if searchErr != nil {
			return fmt.Sprintf("Script file not found: %s (searched in %s and subdirectories)", input.Filename, taskDir), nil
		}
		taskPath = foundPath
		logger.Info("Found script in workspace subdirectory", "path", taskPath)
	}

	// Execute the script
	output, err := executePythonScript(ctx, taskPath)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("Script: %s\n\n%s", taskPath, output), nil
}

func executePythonScript(ctx context.Context, filePath string) (string, error) {
	pyExecutablePath := os.Getenv("EXCEL_AGENT_PYTHON_EXECUTABLE_PATH")
	if pyExecutablePath == "" {
		pyExecutablePath = "python"
	}

	cmd := exec.CommandContext(ctx, pyExecutablePath, filePath)
	cmd.Dir = filepath.Dir(filePath)

	output, err := cmd.CombinedOutput()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return fmt.Sprintf("Python script exited with code %d\n\nOutput:\n%s", exitErr.ExitCode(), string(output)), nil
		}
		return "", fmt.Errorf("failed to execute python script: %w", err)
	}

	return fmt.Sprintf("---\nstdout:%v\n---\nstderr:\n---", string(output)), nil
}

func searchFileInDir(dir string, filename string) (string, error) {
	var foundPath string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && info.Name() == filename {
			foundPath = path
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if foundPath == "" {
		return "", fmt.Errorf("file %s not found in %s", filename, dir)
	}
	return foundPath, nil
}
