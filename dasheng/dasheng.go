package dasheng

import (
	"context"
	"fmt"
	"log"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/adk/prebuilt/deep"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"

	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/dasheng/agents"
	"github.com/newsunlab86/yunshe/dasheng/helpers"
	"github.com/newsunlab86/yunshe/dasheng/msgops"
	"github.com/newsunlab86/yunshe/dasheng/session"
	"github.com/newsunlab86/yunshe/dasheng/tools"
	"github.com/newsunlab86/yunshe/dasheng/utils"
)

func listServiceName(acc *account.Account) string {
	serviceNames := ""
	for _, service := range acc.Fields.Properties.Tools {
		name, ok := service.Parameters["displayName"].(string)
		if ok {
			serviceNames += name + ","
		}
	}
	return serviceNames
}

func RunDasheng(inCtx context.Context, taskID, prompt string, msgChan *common.MsgChan) {
	writer := &utils.MessageWriter{MsgChan: msgChan}
	errorWriter := &utils.ErrorWriter{}
	defer writer.Write([]byte(""))

	ctx, runCancel := context.WithCancel(inCtx)
	defer runCancel()

	acc := common.CtxGetAccount(ctx).(*account.Account)
	tool := common.CtxGetTool(ctx).(*account.Tool)
	llm := acc.GetProvide(tool.Parameters["llm"].(string))

	sess, err := session.GetSession(acc, tool, taskID)
	if err != nil {
		logger.Error("GetSession failed", "err", err)
		buf := []byte{}
		writer.Write(fmt.Appendf(buf, "GetOrCreateSession failed: %v", err))
		return
	}
	ctx = common.CtxWithTaskSession(ctx, sess)

	query := schema.UserMessage(prompt)
	traceCloseFn, startSpanFn := utils.AppendCozeLoopCallbackIfConfigured(ctx)
	defer traceCloseFn(ctx)

	agent, err := newAgent(ctx, llm)
	if err != nil {
		logger.Error("Create agent failed", "err", err)
		buf := []byte{}
		writer.Write(fmt.Appendf(buf, "Create agent failed: %v", err))
		return
	}

	runner := adk.NewRunner(ctx, adk.RunnerConfig{
		Agent:           agent,
		EnableStreaming: true,
		CheckPointStore: session.NewInMemoryStore(),
	})
	ctx, endSpanFn := startSpanFn(ctx, "plan-execute-replan", query)

	session.RegisterAgentCancel(sess.GetTaskID(), runCancel) // topic id is UUID
	defer session.UnregisterAgentCancel(sess.GetTaskID())

	userMsg := msgops.NewUser[*schema.Message](prompt)
	userMsgId, err := sess.Append(userMsg, session.MTChat)
	if err != nil {
		logger.Error("Append user message failed", "err", err)
		buf := []byte{}
		writer.Write(fmt.Appendf(buf, "Append user message failed: %v", err))
		return
	}
	utils.SendNewMessageSSE(userMsgId, msgops.Role(userMsg), "", msgChan)

	if taskID == "" && msgChan.StrMessageChan != nil {
		utils.SendNewTaskSSE(sess.GetTaskID(), msgChan)
	}

	history := sess.GetMessages()
	logger.Info("====", "history", history)

	iter := runner.Run(ctx, history, adk.WithCheckPointID(sess.GetTaskID()))
	result, err := helpers.PrintAndCollect(ctx, iter, helpers.PrintOptions{
		ShowToolCalls:    false,
		ShowToolResults:  false,
		CaptureInterrupt: true,
		ToolResultMaxLen: 1024,
		Out:              writer,
		Err:              errorWriter,
	})
	if err != nil {
		logger.Error("Agent Run failed", "err", err)
		buf := []byte{}
		writer.Write(fmt.Appendf(buf, "Agent Run failed: %v", err))
		return
	}

	endSpanFn(ctx, result.AssistantText)
	assistantText := result.AssistantText
	if result.InterruptInfo != nil {
		assistantText, err = tools.HandleInterrupt(ctx, runner, result.InterruptInfo, sess, msgChan)
		if err != nil {
			logger.Error("Handle interrupt failed", "err", err)
			buf := []byte{}
			writer.Write(fmt.Appendf(buf, "Handle interrupt failed: %v", err))
			return
		}
		logger.Info("interruptInfo", "interruptInfo", result.InterruptInfo)
	}

	assistantMsg := msgops.NewAssistant[*schema.Message](assistantText, []msgops.ToolCall{})
	logger.Info("assistantMsg created...")
	assistantMsgId, err := sess.Append(assistantMsg, session.MTChat)
	if err != nil {
		logger.Error("Append assistant message failed", "err", err)
		buf := []byte{}
		writer.Write(fmt.Appendf(buf, "Append assistant message failed: %v", err))
		return
	}
	utils.SendNewMessageSSE(assistantMsgId, msgops.Role(assistantMsg), assistantText, msgChan)

	log.Printf("Dasheng finished!!!!!!")
}

func newAgent(ctx context.Context, llm *account.Provider) (adk.Agent, error) {
	acc := common.CtxGetAccount(ctx).(*account.Account)
	operator := &LocalOperator{}

	cm, err := utils.NewChatModel(ctx, llm,
		utils.WithMaxTokens(4096),
		utils.WithTemperature(float32(0)),
		utils.WithTopP(float32(2)),
	)
	if err != nil {
		return nil, err
	}

	ca, err := agents.NewCodeAgent(ctx, llm, operator)
	if err != nil {
		return nil, err
	}
	ea, err := agents.NewEmailAgent(ctx, llm, operator)
	if err != nil {
		return nil, err
	}
	sa, err := agents.NewSSHAgent(ctx, llm, operator)
	if err != nil {
		return nil, err
	}
	sta, err := agents.NewStorageAgent(ctx, llm, operator)
	if err != nil {
		return nil, err
	}
	lsa, err := agents.NewLocalShellAgent(ctx, llm, operator)
	if err != nil {
		return nil, err
	}
	lfa, err := agents.NewLocalFileAgent(ctx, llm)
	if err != nil {
		return nil, err
	}

	preprocess := []tools.ToolRequestPreprocess{tools.ToolRequestRepairJSON}
	mainAgentTools := []tool.BaseTool{
		tools.NewWrapTool(tools.NewServiceListTool(), preprocess, nil),
		tools.NewWrapTool(tools.NewServiceConfigTool(), preprocess, nil),
		tools.NewWrapTool(tools.NewLocalToRemoteCopyTool(), preprocess, nil),
		tools.NewWrapTool(tools.NewRemoteToLocalCopyTool(), preprocess, nil),
		tools.NewWrapTool(tools.NewLocalToRemoteMoveTool(), preprocess, nil),
		tools.NewWrapTool(tools.NewRemoteToLocalMoveTool(), preprocess, nil),
		tools.NewWrapTool(tools.NewSendFileTool(), preprocess, nil),
	}

	deepAgent, err := deep.New(ctx, &deep.Config{
		Name:        "MainAgent",
		Description: "MainAgent is the main agent responsible for task routing and management.",
		Instruction: `This is the main agent responsible for task routing and management.
It analyzes user requests and delegates tasks to appropriate sub-agents.
Workflow:
1. First, extract service_name from user's query if mentioned (e.g., "Aliyun Host", "QQ Mail", "Aliyun S3", "Yunshe", "aliyun")
2. The following terms have been set by the user as service_name, and if they appear in the user's task, they MUST be interpreted as service_name first: ` + listServiceName(acc) + `
3. If the user asks what services are available (e.g., "what services do I have", "list my services", "我有哪些服务"), use service_list tool to get all configured services (display name and type), then report them to the user. If the user then wants to operate on one of them, continue with that display name as service_name.
4. Use service_config tool to get the service configuration information
5. Based on the service type, route to corresponding sub-agent:
   - e.g., ssh type: FILE OPERATIONS -> RemoteStorageAgent, SHELL COMMAND EXECUTION -> SSHAgent
   - e.g., email type -> EmailAgent
   - e.g., s3/webdav/local/RClone type -> RemoteStorageAgent
6. If cannot find service configuration, inform user the service does not exist and terminate.
7. CRITICAL: When user mentions "storage" keyword or wants to operate on remote storage (copy/move between storages, access remote files), ALWAYS route to RemoteStorageAgent.
   Examples: "copy file from storage A to storage B", "download file from storage X", "create directory on storage Y", "rename file in storage Z"
8. CROSS-STORAGE OPERATIONS: When user wants to copy files between local filesystem and remote storage, use cross-storage tools directly (DO NOT route to sub-agents):
   - local_to_remote_copy: Copy a single file from local to remote storage
   - remote_to_local_copy: Copy a single file from remote storage to local
   - local_to_remote_copy_dir: Copy a directory from local to remote storage
   - remote_to_local_copy_dir: Copy a directory from remote storage to local
   Examples: "copy local file to remote storage", "download file from storage to local", "upload directory to storage", "sync remote folder to local"
9. If no service_name is mentioned in the query, route to other sub-agents for local execution:
   - LocalFileAgent: For local FILE OPERATIONS ONLY - read file, write file, list directory, delete file, view file content, check directory contents
     Examples: "list files in directory", "read file content", "create file", "delete file", "view directory contents" and so on.
   - LocalShellAgent: For local SHELL COMMAND EXECUTION - run bash/batch scripts, execute system commands, check system status, install packages
     Examples: "run bash/batch script", "execute system command", "check system status", "install package" and so on.
     IMPORTANT: Do NOT use LocalShellAgent for Python scripts (.py files) and for simple file operations.
   - CodeAgent: For Python script execution and code-related operations, such as write, read, analysis, refactoring, debugging, etc.
     Examples: "write Python script", "run Python script", "execute .py file", "analyze code", "refactor", "debug"
     IMPORTANT: ALWAYS route Python script (.py) related requests to CodeAgent
10. - NEVER use LocalShellAgent for simple file operations.
   - NEVER use LocalShellAgent for Python script operations.
   - NEVER use LocalShellAgent or LocalFileAgent for remote storage operations.
11. FILE DELIVERY: When user asks to send/receive/deliver a local file to themselves (e.g. "send the generated image to me as a file"), use send_file_to_user tool directly (DO NOT route to sub-agents).
   - path: file path to send, relative paths are resolved under the task directory
   - file_name: optional display name, defaults to the base name of path
   - The file is delivered to the current chat as an attachment; if the current channel does not support file delivery, inform the user.
   - IMPORTANT: If the file lives in a remote storage (service_name mentioned, e.g. "send the generated image to me as a file"), DO NOT use send_file_to_user. Route to RemoteStorageAgent, which has the send_remote_file_to_user tool to deliver files directly from storage.
`,
		ChatModel:    cm,
		SubAgents:    []adk.Agent{ca, ea, sa, sta, lsa, lfa},
		MaxIteration: 100,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools: mainAgentTools,
			},
		},
		Handlers: []adk.TypedChatModelAgentMiddleware[*schema.Message]{
			tools.NewApprovalMiddleware[*schema.Message](),
			tools.NewSafeToolMiddleware[*schema.Message](),
		},
	})
	if err != nil {
		return nil, err
	}

	return deepAgent, nil
}
