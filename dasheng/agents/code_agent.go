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

func NewCodeAgent(ctx context.Context, llm *account.Provider, operator commandline.Operator) (adk.Agent, error) {
	cm, err := utils.NewChatModel(ctx, llm,
		utils.WithMaxTokens(14125),
		utils.WithTemperature(float32(0.7)),
		utils.WithTopP(float32(1.2)),
	)
	if err != nil {
		return nil, err
	}

	preprocess := []tools.ToolRequestPreprocess{tools.ToolRequestRepairJSON}

	ca, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name:        "CodeAgent",
		Description: "You are an interactive Python code assistant agent. You understand user requirements, write Python code, and execute scripts accordingly.",
		Instruction: `You are a Python code assistant agent. Your workflow is as follows:

1. Understand user requirements clearly
2. Choose the appropriate tool based on the scenario:
   - If user wants to CREATE NEW Python code: use python_writer (writes code to file and executes it automatically)
   - If user wants to RUN EXISTING Python code: use python_runner (executes an already existing script file)
   - If user wants to READ EXISTING Python code: use python_reader (reads content of an existing script file)
3. Always verify the execution results and provide clear feedback to the user

Available tools:
- python_writer: Write Python code to file and execute it immediately (for NEW code)
- python_runner: Execute an existing Python script file (for EXISTING code)
- python_reader: Read an existing Python script file from the workspace scripts directory

Important notices:
- When using python_writer, the code will be automatically executed after writing. You do NOT need to call python_runner afterwards.
- I'm currently running on a ` + runtime.GOOS + ` operating system.`,

		Model: cm,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools: []tool.BaseTool{
					tools.NewWrapTool(tools.NewPythonWriterTool(operator), preprocess, []tools.ToolResponsePostprocess{tools.FilePostProcess}),
					tools.NewWrapTool(tools.NewPythonRunnerTool(operator), preprocess, []tools.ToolResponsePostprocess{tools.FilePostProcess}),
					tools.NewWrapTool(tools.NewPythonReaderTool(operator), preprocess, nil),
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
		MaxIterations: 50,
	})
	if err != nil {
		return nil, err
	}

	return ca, nil
}
