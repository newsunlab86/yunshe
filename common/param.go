package common

import (
	"context"
	"log"
	"sync"
)

type Object struct {
	IsBucket bool   `json:"IsBucket"`
	IsDir    bool   `json:"IsDir"`
	Size     int64  `json:"Size"`
	MimeType string `json:"MimeType"`
	ModTime  string `json:"ModTime"`
	Name     string `json:"Name"`
	Path     string `json:"Path"`
}

type ListRequest struct {
	Fs     string `json:"fs"`
	Remote string `json:"remote"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

type SearchRequest struct {
	Fs     string `json:"fs"`
	Remote string `json:"remote"`
	Query  string `json:"query"`
}

type MoveFileRequest struct {
	DstFS     string `json:"dstFs"`
	DstRemote string `json:"dstRemote"`
	SrcFS     string `json:"srcFs"`
	SrcRemote string `json:"srcRemote"`
}

type MoveRequest struct {
	DstFS string `json:"dstFs"`
	SrcFS string `json:"srcFs"`
}

type ObjectRequest struct {
	Fs     string `json:"fs"`
	Remote string `json:"remote"`
}

type MarkRequest struct {
	ObjectRequest

	Flags []interface{} `json:"flags"`
	Clear []interface{} `json:"clear"`
}

type MsgChan struct {
	StrMessageChan    chan string
	NormalMessageChan chan *MsgInfo
}

type MsgInfo struct {
	Content  string
	Finished bool
}

const (
	SSEEventMeta    = "meta"
	SSEEventMessage = "message"
)

func BuildSSEEvent(eventType, data string) string {
	return "event: " + eventType + "\ndata: " + data + "\n\n"
}

const customBizKey = "biz"

func InitContextParams(ctx context.Context) context.Context {
	return context.WithValue(ctx, customBizKey, &sync.Map{}) // nolint
}

func AppendContextParams(ctx context.Context, values map[string]interface{}) {
	params, ok := ctx.Value(customBizKey).(*sync.Map)
	if !ok {
		log.Printf("[params.AppendContextParams] Failed to get params from context")
		return
	}

	for k, v := range values {
		params.Store(k, v)
	}
}

func GetTypedContextParams[T any](ctx context.Context, mapKey string) (T, bool) {
	var empty T
	value, ok := getContextParams(ctx, mapKey)
	if !ok {
		return empty, false
	}
	valueT, ok := value.(T)
	if !ok {
		return empty, false
	}
	return valueT, true
}

func MustGetContextParams[T any](ctx context.Context, mapKey string) T {
	var empty T
	value, ok := getContextParams(ctx, mapKey)
	if !ok {
		log.Printf("[params.MustGetContextParams] cannot get key: %v", mapKey)
		return empty
	}
	valueT, ok := value.(T)
	if !ok {
		log.Printf("[params.MustGetContextParams] value not string, key: %v", mapKey)
		return empty
	}
	return valueT
}

func getContextParams(ctx context.Context, mapKey string) (interface{}, bool) {
	params, ok := ctx.Value(customBizKey).(*sync.Map)
	if !ok {
		log.Printf("[params.GetContextParams] Failed to get params from context")
		return nil, false
	}

	return params.Load(mapKey)
}
