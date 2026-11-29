package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"

	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/i18n"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/dasheng/helpers"
	"github.com/newsunlab86/yunshe/dasheng/msgops"
	"github.com/newsunlab86/yunshe/dasheng/session"
	"github.com/newsunlab86/yunshe/dasheng/utils"
)

const SSEEventNewTopic = "tool_approval"
const approvalTimeout = 5 * time.Minute

type SSEToolApproval struct {
	Event     string `json:"event"`
	TaskID    string `json:"task_id"`
	ToolName  string `json:"tool_name"`
	Arguments string `json:"arguments"`
}

type approvalMiddleware[M adk.MessageType] struct {
	*adk.TypedBaseChatModelAgentMiddleware[M]
}

func NewApprovalMiddleware[M adk.MessageType]() adk.TypedChatModelAgentMiddleware[M] {
	return &approvalMiddleware[M]{
		TypedBaseChatModelAgentMiddleware: &adk.TypedBaseChatModelAgentMiddleware[M]{},
	}
}

func (m *approvalMiddleware[M]) WrapInvokableToolCall(
	_ context.Context,
	endpoint adk.InvokableToolCallEndpoint,
	tCtx *adk.ToolContext,
) (adk.InvokableToolCallEndpoint, error) {
	if tCtx.Name != "execute" {
		return endpoint, nil
	}
	return func(ctx context.Context, args string, opts ...tool.Option) (string, error) {
		wasInterrupted, _, storedArgs := tool.GetInterruptState[string](ctx)
		if !wasInterrupted {
			return "", tool.StatefulInterrupt(ctx, &ApprovalInfo{
				ToolName:        tCtx.Name,
				ArgumentsInJSON: args,
			}, args)
		}

		isTarget, hasData, data := tool.GetResumeContext[*ApprovalResult](ctx)
		if isTarget && hasData {
			if data.Approved {
				return endpoint(ctx, storedArgs, opts...)
			}
			if data.DisapproveReason != nil {
				return fmt.Sprintf("tool '%s' disapproved: %s", tCtx.Name, *data.DisapproveReason), nil
			}
			return fmt.Sprintf("tool '%s' disapproved", tCtx.Name), nil
		}

		isTarget, _, _ = tool.GetResumeContext[any](ctx)
		if !isTarget {
			return "", tool.StatefulInterrupt(ctx, &ApprovalInfo{
				ToolName:        tCtx.Name,
				ArgumentsInJSON: storedArgs,
			}, storedArgs)
		}

		return endpoint(ctx, storedArgs, opts...)
	}, nil
}

func (m *approvalMiddleware[M]) WrapStreamableToolCall(
	_ context.Context,
	endpoint adk.StreamableToolCallEndpoint,
	tCtx *adk.ToolContext,
) (adk.StreamableToolCallEndpoint, error) {
	if tCtx.Name != "execute" {
		return endpoint, nil
	}
	return func(ctx context.Context, args string, opts ...tool.Option) (*schema.StreamReader[string], error) {
		wasInterrupted, _, storedArgs := tool.GetInterruptState[string](ctx)
		if !wasInterrupted {
			return nil, tool.StatefulInterrupt(ctx, &ApprovalInfo{
				ToolName:        tCtx.Name,
				ArgumentsInJSON: args,
			}, args)
		}

		isTarget, hasData, data := tool.GetResumeContext[*ApprovalResult](ctx)
		if isTarget && hasData {
			if data.Approved {
				return endpoint(ctx, storedArgs, opts...)
			}
			if data.DisapproveReason != nil {
				return helpers.SingleChunkReader(fmt.Sprintf("tool '%s' disapproved: %s", tCtx.Name, *data.DisapproveReason)), nil
			}
			return helpers.SingleChunkReader(fmt.Sprintf("tool '%s' disapproved", tCtx.Name)), nil
		}

		isTarget, _, _ = tool.GetResumeContext[any](ctx)
		if !isTarget {
			return nil, tool.StatefulInterrupt(ctx, &ApprovalInfo{
				ToolName:        tCtx.Name,
				ArgumentsInJSON: storedArgs,
			}, storedArgs)
		}

		return endpoint(ctx, storedArgs, opts...)
	}, nil
}

func SendApprovalMarkdown(info *ApprovalInfo, session_ *session.UserTask[*schema.Message], msgChan *common.MsgChan) error {
	approvalText := fmt.Sprintf("## %s\n\n", i18n.GetMessage("approval.request.title"))
	approvalText += fmt.Sprintf("**%s**: `%s`\n\n", i18n.GetMessage("approval.tool"), info.ToolName)
	approvalText += fmt.Sprintf("**%s**: `%s`\n\n", i18n.GetMessage("approval.arguments"), info.ArgumentsInJSON)
	approvalText += "---\n\n"
	approvalText += fmt.Sprintf("**%s**: \n\n", i18n.GetMessage("approval.request.content"))
	approvalText += fmt.Sprintf("- %s\n\n", i18n.GetMessage("approval.request.keywords.accept"))
	approvalText += fmt.Sprintf("- %s\n\n", i18n.GetMessage("approval.request.keywords.reject"))
	approvalText += fmt.Sprintf("%s\n\n", i18n.GetMessage("approval.request.keywords.timeout"))

	msgChan.NormalMessageChan <- &common.MsgInfo{
		Content:  approvalText,
		Finished: true,
	}

	logger.Info("Approval message sent", "session_id", session_.GetTaskID(), "tool", info.ToolName)
	return nil
}

func sendApprovalSSEEvent(info *ApprovalInfo, session_ *session.UserTask[*schema.Message], msgChan *common.MsgChan) error {
	newApproval := SSEToolApproval{
		Event:     SSEEventNewTopic,
		TaskID:    session_.GetTaskID(),
		ToolName:  info.ToolName,
		Arguments: info.ArgumentsInJSON,
	}
	metaJSON, _ := json.Marshal(newApproval)
	sseEvent := common.BuildSSEEvent(common.SSEEventMeta, string(metaJSON))
	if msgChan.StrMessageChan != nil {
		select {
		case msgChan.StrMessageChan <- sseEvent:
		default:
		}
	}
	return nil
}

func HandleInterrupt[M adk.MessageType](ctx context.Context, runner *adk.TypedRunner[M], interruptInfo *adk.InterruptInfo, session_ *session.UserTask[*schema.Message], msgChan *common.MsgChan) (string, error) {
	writer := &utils.MessageWriter{MsgChan: msgChan}
	errorWriter := &utils.ErrorWriter{}
	for _, ic := range interruptInfo.InterruptContexts {
		if !ic.IsRootCause {
			continue
		}

		info, ok := ic.Info.(*ApprovalInfo)
		if !ok {
			continue
		}

		if msgChan.NormalMessageChan != nil {
			if err := SendApprovalMarkdown(info, session_, msgChan); err != nil {
				return "", fmt.Errorf("failed to send approval markdown message: %w", err)
			}
		} else if err := sendApprovalSSEEvent(info, session_, msgChan); err != nil {
			return "", fmt.Errorf("failed to send approval SSE message: %w", err)
		}

		assistantText := i18n.GetMessage("approval.request") + ":\n"
		assistantText += fmt.Sprintf(" - %s: %s\n", i18n.GetMessage("approval.tool"), info.ToolName)
		assistantText += fmt.Sprintf(" - %s: %s\n", i18n.GetMessage("approval.arguments"), info.ArgumentsInJSON)

		approvalReq := msgops.NewAssistant[*schema.Message](assistantText, []msgops.ToolCall{})
		if _, err := session_.Append(approvalReq, session.MTApprovalRequest); err != nil {
			return "", fmt.Errorf("failed to append approval request message: %w", err)
		}

		var msg []interface{}
		timedOut := false
		select {
		case msg = <-session_.GetApproval():
		case <-time.After(approvalTimeout):
			timedOut = true
			fmt.Println("Approval timeout, rejected by default")
		case <-ctx.Done():
			return "", fmt.Errorf("context cancelled while waiting for approval: %w", ctx.Err())
		}

		var resumeData *ApprovalResult
		var shouldCancelAgent bool
		if timedOut {
			reason := "approval timeout"
			resumeData = &ApprovalResult{Approved: false, DisapproveReason: &reason}
			shouldCancelAgent = true
		} else {
			flags := make([]string, len(msg))
			for i, item := range msg {
				if s, ok := item.(string); ok {
					flags[i] = s
				} else {
					flags[i] = fmt.Sprintf("%v", item)
				}
			}
			if len(flags) > 0 && (flags[0] == "approved") {
				resumeData = &ApprovalResult{Approved: true}
				logger.Debug("Approved, executing...")
				fmt.Fprintln(writer, "Approved, executing...")
			} else {
				resumeData = &ApprovalResult{Approved: false}
				shouldCancelAgent = true
				logger.Debug("Rejected")
				fmt.Fprintln(writer, "Rejected")
			}
		}

		resultText := i18n.GetMessage("approval.response.accept")
		if timedOut {
			resultText = i18n.GetMessage("approval.response.timeout")
		}
		if !resumeData.Approved {
			resultText = i18n.GetMessage("approval.response.reject")
		}

		userText := fmt.Sprintf("%s: **%s**\n", i18n.GetMessage("approval.response"), resultText)
		userText += fmt.Sprintf(" - %s: %s\n", i18n.GetMessage("approval.tool"), info.ToolName)
		userText += fmt.Sprintf(" - %s: %s\n", i18n.GetMessage("approval.arguments"), info.ArgumentsInJSON)

		approvalResp := msgops.NewUser[*schema.Message](userText)
		if _, err := session_.Append(approvalResp, session.MTApprovalResponse); err != nil {
			return "", fmt.Errorf("failed to append approval response message: %w", err)
		}

		if shouldCancelAgent {
			session.CancelAgent(session_.GetTaskID())
			if timedOut {
				return fmt.Sprintf("tool '%s' (arguments: %s) timed out waiting for approval", info.ToolName, info.ArgumentsInJSON), nil
			}
			return fmt.Sprintf("tool '%s' (arguments: %s) disapproved by user", info.ToolName, info.ArgumentsInJSON), nil
		}

		events, err := runner.ResumeWithParams(ctx, session_.GetTaskID(), &adk.ResumeParams{
			Targets: map[string]any{
				ic.ID: resumeData,
			},
		})
		if err != nil {
			return "", fmt.Errorf("failed to resume: %w", err)
		}

		resumeResult, err := helpers.PrintAndCollect(ctx, events, helpers.PrintOptions{
			ShowToolCalls:    true,
			ShowToolResults:  true,
			CaptureInterrupt: true,
			Out:              writer,
			Err:              errorWriter,
		})
		if err != nil {
			return "", err
		}

		if resumeResult.InterruptInfo != nil {
			return HandleInterrupt(ctx, runner, resumeResult.InterruptInfo, session_, msgChan)
		}

		return resumeResult.AssistantText, nil
	}

	return "", fmt.Errorf("no root cause interrupt context found")
}

type ApprovalInfo struct {
	ToolName        string
	ArgumentsInJSON string
}

type ApprovalResult struct {
	Approved         bool
	DisapproveReason *string
}

func (ai *ApprovalInfo) String() string {
	return fmt.Sprintf("tool '%s' interrupted with arguments '%s', waiting for your approval, "+
		"please answer with Y/N",
		ai.ToolName, ai.ArgumentsInJSON)
}

func init() {
	schema.Register[*ApprovalInfo]()
}

type InvokableApprovableTool struct {
	tool.InvokableTool
}

func (i InvokableApprovableTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return i.InvokableTool.Info(ctx)
}

func (i InvokableApprovableTool) InvokableRun(ctx context.Context, argumentsInJSON string,
	opts ...tool.Option,
) (string, error) {
	toolInfo, err := i.Info(ctx)
	if err != nil {
		return "", err
	}

	wasInterrupted, _, storedArguments := tool.GetInterruptState[string](ctx)
	if !wasInterrupted {
		return "", tool.StatefulInterrupt(ctx, &ApprovalInfo{
			ToolName:        toolInfo.Name,
			ArgumentsInJSON: argumentsInJSON,
		}, argumentsInJSON)
	}

	isResumeTarget, hasData, data := tool.GetResumeContext[*ApprovalResult](ctx)
	if isResumeTarget && hasData {
		if data.Approved {
			return i.InvokableTool.InvokableRun(ctx, storedArguments, opts...)
		}

		if data.DisapproveReason != nil {
			return fmt.Sprintf("tool '%s' disapproved, reason: %s", toolInfo.Name, *data.DisapproveReason), nil
		}

		return fmt.Sprintf("tool '%s' disapproved", toolInfo.Name), nil
	}

	isResumeTarget, _, _ = tool.GetResumeContext[any](ctx)
	if !isResumeTarget {
		return "", tool.StatefulInterrupt(ctx, &ApprovalInfo{
			ToolName:        toolInfo.Name,
			ArgumentsInJSON: storedArguments,
		}, storedArguments)
	}

	return i.InvokableTool.InvokableRun(ctx, storedArguments, opts...)
}

// NewSafeToolMiddleware converts tool errors into error-message strings so that
// a non-zero exit code or mid-stream failure is returned to the model as a
// readable tool result instead of aborting the agent pipeline.
func NewSafeToolMiddleware[M adk.MessageType]() adk.TypedChatModelAgentMiddleware[M] {
	return &safeToolMiddleware[M]{
		TypedBaseChatModelAgentMiddleware: &adk.TypedBaseChatModelAgentMiddleware[M]{},
	}
}

type safeToolMiddleware[M adk.MessageType] struct {
	*adk.TypedBaseChatModelAgentMiddleware[M]
}

func (m *safeToolMiddleware[M]) WrapInvokableToolCall(
	_ context.Context,
	endpoint adk.InvokableToolCallEndpoint,
	_ *adk.ToolContext,
) (adk.InvokableToolCallEndpoint, error) {
	return func(ctx context.Context, args string, opts ...tool.Option) (string, error) {
		result, err := endpoint(ctx, args, opts...)
		if err != nil {
			if _, ok := compose.IsInterruptRerunError(err); ok {
				return "", err
			}
			return fmt.Sprintf("[tool error] %v", err), nil
		}
		return result, nil
	}, nil
}

func (m *safeToolMiddleware[M]) WrapStreamableToolCall(
	_ context.Context,
	endpoint adk.StreamableToolCallEndpoint,
	_ *adk.ToolContext,
) (adk.StreamableToolCallEndpoint, error) {
	return func(ctx context.Context, args string, opts ...tool.Option) (*schema.StreamReader[string], error) {
		sr, err := endpoint(ctx, args, opts...)
		if err != nil {
			if _, ok := compose.IsInterruptRerunError(err); ok {
				return nil, err
			}
			return SingleChunkReader(fmt.Sprintf("[tool error] %v", err)), nil
		}
		return safeWrapReader(sr), nil
	}, nil
}

// SingleChunkReader returns a StreamReader that emits one string then EOF.
func SingleChunkReader(msg string) *schema.StreamReader[string] {
	r, w := schema.Pipe[string](1)
	_ = w.Send(msg, nil)
	w.Close()
	return r
}

// safeWrapReader proxies chunks from sr; on a stream error it emits the error
// as a final chunk instead of propagating it, so the model sees a complete
// (if error-annotated) tool result rather than a pipeline failure.
func safeWrapReader(sr *schema.StreamReader[string]) *schema.StreamReader[string] {
	r, w := schema.Pipe[string](64)
	go func() {
		defer w.Close()
		for {
			chunk, err := sr.Recv()
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				_ = w.Send(fmt.Sprintf("\n[tool error] %v", err), nil)
				return
			}
			_ = w.Send(chunk, nil)
		}
	}()
	return r
}
