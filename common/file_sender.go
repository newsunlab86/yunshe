package common

import "context"

type FileSender interface {
	SendFile(ctx context.Context, store interface{}, remote string) error
}

type fileSenderKey struct{}

func CtxWithFileSender(ctx context.Context, s FileSender) context.Context {
	return context.WithValue(ctx, fileSenderKey{}, s)
}

func CtxGetFileSender(ctx context.Context) (FileSender, bool) {
	s, ok := ctx.Value(fileSenderKey{}).(FileSender)
	return s, ok
}
