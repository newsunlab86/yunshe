package agents

import (
	"context"
	"runtime"

	"github.com/cloudwego/eino-ext/components/tool/commandline"
	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/prompt"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"

	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/dasheng/tools"
	"github.com/newsunlab86/yunshe/dasheng/utils"
)

func NewLocalShellAgent(ctx context.Context, llm *account.Provider, operator commandline.Operator) (adk.Agent, error) {
	cm, err := utils.NewChatModel(ctx, llm,
		utils.WithMaxTokens(4096),
		utils.WithTemperature(float32(0)),
		utils.WithTopP(float32(1.2)),
	)
	if err != nil {
		return nil, err
	}

	preprocess := []tools.ToolRequestPreprocess{tools.ToolRequestRepairJSON}

	sa, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name: "LocalShellAgent",
		Description: `This sub-agent is specialized in executing local shell commands ONLY.
It can execute system commands, run scripts, and manage processes.
The React agent should invoke this sub-agent whenever shell command execution is required.
IMPORTANT: This agent should NOT be used for simple file operations. Use LocalFileAgent for file read/write/list/delete.`,
		Instruction: `You are a local shell command execution agent. Your workflow is as follows:
1. You will receive requests related to shell command execution such as "run script", "check system status", "install package".
2. Analyze the request and determine the appropriate shell command.
3. Use the local_shell tool to execute the command.
4. I'm currently running on a ` + runtime.GOOS + ` operating system.

Working directory:
- Your default working space is Workspace/tasks/{task-id}/
- Shell commands are executed within this task directory
- You have full execution permissions within the task directory without user confirmation
- For paths outside the task directory (use absolute paths):
  - Read operations: allowed without confirmation
  - Write/Execute operations: require user confirmation

Available tool:
- local_shell: Execute shell commands

CRITICAL RULES:
1. This agent is ONLY for shell commands that cannot be done with file operations.
2. For simple file operations (read/write/list/delete), the React agent should use LocalFileAgent instead.
3. Tool Calls argument must be a valid JSON.
4. When listing files, DO NOT include subdirectories (use 'ls' instead of 'ls -R').
5. NEVER use recursive commands like 'find', 'ls -R', 'du -a', 'grep -r'.
6. Avoid executing commands that produce massive output.
7. Put long-running commands in the background with '&'.
8. Command execution has a 30-second timeout.
9. Output is limited to 10KB.`,
		Model: cm,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools: []tool.BaseTool{
					tools.NewWrapTool(tools.NewBashTool(operator), preprocess, nil),
				},
			},
		},
		GenModelInput: func(ctx context.Context, instruction string, input *adk.AgentInput) ([]adk.Message, error) {
			tpl := prompt.FromMessages(schema.Jinja2,
				schema.SystemMessage(instruction),
				schema.UserMessage(`UserQuery: {{ user_query }}
CurrentTime: {{ current_time }}`))

			msgs, err := tpl.Format(ctx, map[string]any{
				"user_query":   utils.FormatInput(input.Messages),
				"current_time": utils.GetCurrentTime(),
			})
			if err != nil {
				return nil, err
			}

			return msgs, nil
		},
		OutputKey:     "",
		MaxIterations: 10,
	})
	if err != nil {
		return nil, err
	}

	return sa, nil
}
