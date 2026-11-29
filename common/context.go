package common

import "context"

type contextKey string

const (
	account     contextKey = "account"
	tool        contextKey = "tool"
	botName     contextKey = "botName"
	logID       contextKey = "logID"
	TaskSession contextKey = "taskSession"
)

func CtxWithTaskSession(ctx context.Context, taskSession any) context.Context {
	return context.WithValue(ctx, TaskSession, taskSession)
}

func CtxGetTaskSession(ctx context.Context) any {
	return ctx.Value(TaskSession)
}

func CtxWithAccount(ctx context.Context, a any) context.Context {
	return context.WithValue(ctx, account, a)
}

func CtxGetAccount(ctx context.Context) any {
	return ctx.Value(account)
}

func CtxWithTool(ctx context.Context, t any) context.Context {
	return context.WithValue(ctx, tool, t)
}

func CtxGetTool(ctx context.Context) any {
	return ctx.Value(tool)
}

func CtxWithBotName(ctx context.Context, botName string) context.Context {
	return context.WithValue(ctx, botName, botName)
}

func CtxGetBotName(ctx context.Context) (string, bool) {
	botName, ok := ctx.Value(botName).(string)
	return botName, ok
}

func CtxWithLogID(ctx context.Context, logID string) context.Context {
	return context.WithValue(ctx, logID, logID)
}

func CtxGetLogID(ctx context.Context) (string, bool) {
	logID, ok := ctx.Value(logID).(string)
	return logID, ok
}
