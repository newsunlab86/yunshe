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

func NewEmailAgent(ctx context.Context, llm *account.Provider, operator commandline.Operator) (adk.Agent, error) {
	cm, err := utils.NewChatModel(ctx, llm,
		utils.WithMaxTokens(4096),
		utils.WithTemperature(float32(0)),
		utils.WithTopP(float32(1.2)),
	)
	if err != nil {
		return nil, err
	}

	preprocess := []tools.ToolRequestPreprocess{tools.ToolRequestRepairJSON}

	ea, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name: "EmailAgent",
		Description: `This sub-agent is specialized in handling email operations.
It can fetch emails from configured email accounts, list email contents, and search for specific emails.
The React agent should invoke this sub-agent whenever email-related operations are required.`,
		Instruction: `You are an email handling agent. Your workflow is as follows:
1. You will receive requests related to email operations such as "fetch emails from QQ email account" or "list latest 5 emails".
2. You need to identify the email account name from the user's query (e.g., "QQ" refers to the QQ email account).
3. Use the email tool to perform the requested operation.

Available email operations:
- list: List emails from a specific folder, use email_list tool
- get_body: Get the body of a specific email, use email_get_body tool
- search: Search emails by keyword, use email_search tool
- delete: Delete a specific email, use email_delete tool

Notice:
1. Tool Calls argument must be a valid JSON.
2. Always extract the email account name from user's query.
3. Default folder is INBOX if not specified.
4. Default limit is 10 emails if not specified.`,
		Model: cm,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools: []tool.BaseTool{
					tools.NewWrapTool(tools.NewEmailTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewEmailGetBodyTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewEmailDeleteTool(), preprocess, nil),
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

	return ea, nil
}
