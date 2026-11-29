package tools

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/cloudwego/eino-ext/components/tool/commandline"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/dasheng/utils"
)

var bashToolInfo = &schema.ToolInfo{
	Name: "local_shell",
	Desc: `Execute local command line operations, use this tool when managing local operations
- When calling this tool, XML escaping is not allowed for the content in the command parameter
- Can NOT install any software packages
- Can use pip to install Python dependencies
- If you only want to view specific lines of a file (e.g., lines 10-25), execute: sed -n 10,25p /file/path
- Do not execute commands that generate massive output, e.g., when listing files in a directory, do not include files in subdirectories
- Run time-consuming commands in the background, e.g., sleep 10 &, or start service programs in the background
- CRITICAL: NEVER use recursive commands like 'find', 'ls -R', 'du -a', 'grep -r' as they may take too long
- Command execution has a 30-second timeout - commands exceeding this will be terminated
- Output is limited to 10KB - excessive output will be truncated

Parameters:
- command: Shell command to execute

Note: Commands operate in the task directory Workspace/tasks/{task-id}/ by default`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"command": {
			Type:     "string",
			Desc:     `Shell command to execute, if user is to view file list, do not include files in subdirectories`,
			Required: true,
		},
	}),
}

func NewBashTool(op commandline.Operator) tool.InvokableTool {
	return &bashTool{op: op}
}

type bashTool struct {
	op commandline.Operator
}

func (b *bashTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return bashToolInfo, nil
}

type shellInput struct {
	Command string `json:"command"`
}

func (b *bashTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("bashTool InvokableRun...")
	input := &shellInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}
	if len(input.Command) == 0 {
		return "command cannot be empty", nil
	}

	interrupt, err := DoApproval(ctx, b, "bash", input.Command, argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Command approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	o := tool.GetImplSpecificOptions(&utils.Options{Op: b.op}, opts...)
	cmd, err := o.Op.RunCommand(ctx, strings.Split(input.Command, " "))
	if err != nil {
		if strings.HasPrefix(err.Error(), "internal error") {
			return err.Error(), nil
		}
		return "", err
	}
	return utils.FormatCommandOutput(cmd), nil
}
