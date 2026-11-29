package agents

import (
	"context"
	"runtime"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/prompt"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"

	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/dasheng/tools"
	"github.com/newsunlab86/yunshe/dasheng/utils"
)

func NewLocalFileAgent(ctx context.Context, llm *account.Provider) (adk.Agent, error) {
	cm, err := utils.NewChatModel(ctx, llm,
		utils.WithMaxTokens(4096),
		utils.WithTemperature(float32(0)),
		utils.WithTopP(float32(1.3)),
	)
	if err != nil {
		return nil, err
	}

	preprocess := []tools.ToolRequestPreprocess{tools.ToolRequestRepairJSON}

	sa, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name: "LocalFileAgent",
		Description: `This sub-agent is specialized in handling local file operations.
The React agent should invoke this sub-agent whenever local file operations are required.`,
		Instruction: `You are a local file operation agent. Your workflow is as follows:
1. You will receive requests related to local file operations such as "read file", "write file", "list directory", "delete file", "move file", "copy file".
2. Use the appropriate file tool to perform the requested operation.
3. I'm currently running on a ` + runtime.GOOS + ` operating system.

Working directory:
- Your default working space is Workspace/tasks/{task-id}/
- All relative paths are resolved to this task directory
- You have full read/write/delete permissions within the task directory without user confirmation
- For paths outside the task directory (use absolute paths):
  - Read operations: allowed without confirmation
  - Write/Delete/Move/Copy operations: require user confirmation

Available tools:
- local_file_read: Read text file content
- local_file_list: List files in a directory
- local_file_write: Write content to file or create a new file
- local_file_delete: Delete files or directories
- local_file_mkdir: Create a directory
- local_file_move: Move or rename files or directories
- local_file_copy: Copy files or directories
- local_file_rename: Rename files or directories

Notice:
1. Tool Calls argument must be a valid JSON.
2. If local_file_read indicates the file is binary, this is the final result.
3. When listing files, only list the directory requested by the user.
4. Use relative paths for files within the task directory.
5. Use absolute paths for files outside the task directory.`,
		Model: cm,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools: []tool.BaseTool{
					tools.NewWrapTool(tools.NewLocalFileReadTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewLocalFileListTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewLocalFileWriteTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewLocalFileDeleteTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewLocalFileMkdirTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewLocalFileMoveTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewLocalFileCopyTool(), preprocess, nil),
					tools.NewWrapTool(tools.NewLocalFileRenameTool(), preprocess, nil),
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
