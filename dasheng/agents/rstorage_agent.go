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

func NewStorageAgent(ctx context.Context, llm *account.Provider, operator commandline.Operator) (adk.Agent, error) {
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
		Name: "RemoteStorageAgent",
		Description: `This sub-agent is specialized in handling remote file storage operations.
It can manage files on remote storage services like S3, WebDAV, etc.
The React agent should invoke this sub-agent whenever remote file storage operations are required.`,
		Instruction: `You are a storage agent for remote file management. Your workflow is as follows:
1. You will receive requests related to remote storage operations such as "delete'Alibaba Cloud S3' file 'xx', 'Alibaba Cloud S3' refers to the configured storage".
2. You need to identify the storage service name from the user's query (e.g., "Alibaba Cloud S3" refers to the configured storage).
3. Use the remote_storage tool to perform the requested operation.

Available storage operations:
- list: List files in a directory, use remote_storage_list tool
- read: Read file content, use remote_storage_read tool
- delete: Delete a file, use remote_storage_delete tool
- mkdir: Create a directory, use remote_storage_mkdir tool
- write: Write content to file, use remote_storage_write tool
- move: Move or rename files/directories, use remote_storage_move tool
- copy: Copy files/directories, use remote_storage_copy tool
- rename: Rename files/directories, use remote_storage_rename tool
- send: Send a file from remote storage to the current chat user, use send_remote_file_to_user tool

Notice:
1. Tool Calls argument must be a valid JSON.
2. Always extract the storage name from user's query.
3. Be careful with delete operations as they cannot be undone.
4. For move and copy operations, the system will automatically detect whether the source is a file or directory.
5. The rename tool is a convenience wrapper around the move tool for simple renaming operations.
6. When the user asks to send/deliver a file stored in remote storage to themselves (e.g. "send the generated image to me as a file"), use send_remote_file_to_user tool.`,
		Model: cm,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools: []tool.BaseTool{
					tools.NewWrapTool(tools.NewRemoteStorageListTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewRemoteStorageReadTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewRemoteStorageDeleteTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewRemoteStorageMkdirTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewRemoteStorageWriterTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewRemoteStorageMoveTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewRemoteStorageCopyTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewRemoteStorageRenameTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewSendRemoteFileTool(), preprocess, nil),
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
