package channel

import (
	"context"
	"fmt"
	"net/http"
	"runtime/debug"

	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/dasheng"
)

type Web struct {
	TaskID  string
	W       http.ResponseWriter
	Flusher http.Flusher
	Ctx     context.Context
	cancel  context.CancelFunc
	Prompt  string
}

func NewWeb(account *account.Account, tid, taskID, prompt string, bodyData []byte, w http.ResponseWriter, flusher http.Flusher) *Web {
	tool := account.GetTool(tid)
	if tool == nil {
		logger.Error("tool not found", "tid", tid)
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	ctx = common.CtxWithBotName(ctx, account.Fields.DisplayName)
	ctx = common.CtxWithAccount(ctx, account)
	ctx = common.CtxWithTool(ctx, tool)

	web := &Web{
		TaskID:  taskID,
		Prompt:  prompt,
		W:       w,
		Flusher: flusher,
		Ctx:     ctx,
		cancel:  cancel,
	}

	return web
}

func (web *Web) sendTextStream(messageChan *common.MsgChan) {
	for msg := range messageChan.StrMessageChan {
		fmt.Fprintf(web.W, "%s", msg)
		web.Flusher.Flush()
	}
}

func (web *Web) SendMsg(msgContent string) {
	fmt.Fprint(web.W, msgContent)
	web.Flusher.Flush()
}

func (web *Web) Exec() {
	var msgChan *common.MsgChan
	msgChan = &common.MsgChan{
		StrMessageChan: make(chan string),
	}

	go web.exeLLM(msgChan)
	web.exeChannel(msgChan)
}

func (web *Web) exeChannel(messageChan *common.MsgChan) {
	defer func() {
		if err := recover(); err != nil {
			logger.ErrorCtx(web.Ctx, "handleUpdate panic err", "err", err, "stack", string(debug.Stack()))
		}
	}()

	web.sendTextStream(messageChan)
}

func (web *Web) exeLLM(msgChan *common.MsgChan) {
	defer func() {
		if err := recover(); err != nil {
			logger.ErrorCtx(web.Ctx, "GetContent panic err", "err", err, "stack", string(debug.Stack()))
		}
		if msgChan.NormalMessageChan != nil {
			close(msgChan.NormalMessageChan)
		}

		if msgChan.StrMessageChan != nil {
			close(msgChan.StrMessageChan)
		}
	}()

	dasheng.RunDasheng(web.Ctx, web.TaskID, web.Prompt, msgChan)
}
