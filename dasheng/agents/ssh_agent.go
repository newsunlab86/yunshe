package agents

import (
	"context"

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

func NewSSHAgent(ctx context.Context, llm *account.Provider, operator commandline.Operator) (adk.Agent, error) {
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
		Name: "SSHAgent",
		Description: `This sub-agent is specialized in handling remote SSH operations.
It can list files on remote hosts, execute shell commands, and manage files on remote systems.
The React agent should invoke this sub-agent whenever remote host operations are required.`,
		Instruction: `You are an SSH agent for remote host management. Your workflow is as follows:
1. You will receive requests related to remote host operations such as "list files in root directory of Alibaba Cloud host".
2. You need to identify the host name from the user's query (e.g., "Alibaba Cloud host" refers to the configured host).
3. Use the ssh tool to perform the requested operation.

Available SSH operations:
- list: List files in a directory on remote host
- exec: Execute shell commands on remote host

CRITICAL RULES:
1. Tool Calls argument must be a valid JSON.
2. Always extract the host name from user's query.
3. Default path is "/" if not specified.
4. When listing files, DO NOT use recursive options like 'ls -R' or 'find'.
5. NEVER execute commands that scan entire directory trees or produce massive output.
6. Command execution has a 30-second timeout.
7. Output is limited to 10KB - excessive output will be truncated.
8. If user wants to search for files, use specific paths and avoid scanning entire directory trees.`,
		Model: cm,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools: []tool.BaseTool{
					tools.NewWrapTool(tools.NewSSHTool(), preprocess, nil),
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
