package utils

import (
	"encoding/json"

	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
)

const SSEEventNewTask = "new_task"
const SSEEventNewMessage = "new_message"

type SSENewTopic struct {
	Event  string `json:"event"`
	TaskID string `json:"task_id"`
}

type SSENewMessage struct {
	Event     string `json:"event"`
	MessageID string `json:"message_id"`
	Role      string `json:"role"`
	Message   string `json:"message"`
}

type MessageWriter struct {
	MsgChan *common.MsgChan
}
type ErrorWriter struct{}

func (w *MessageWriter) Write(p []byte) (n int, err error) {
	msgLen := len(p)
	if w.MsgChan.NormalMessageChan != nil {
		w.MsgChan.NormalMessageChan <- &common.MsgInfo{
			Content:  string(p),
			Finished: msgLen == 0,
		}
		return msgLen, nil
	}
	if w.MsgChan.StrMessageChan != nil && msgLen > 0 {
		jsonData, _ := json.Marshal(map[string]string{"message": string(p)})
		w.MsgChan.StrMessageChan <- common.BuildSSEEvent(common.SSEEventMessage, string(jsonData))
	}
	return len(p), nil
}

func (w *ErrorWriter) Write(p []byte) (n int, err error) {
	logger.Error(string(p))
	return len(p), nil
}

func SendNewTaskSSE(taskId string, msgChan *common.MsgChan) {
	if msgChan.StrMessageChan == nil {
		return
	}

	newTopic := SSENewTopic{
		Event:  SSEEventNewTask,
		TaskID: taskId,
	}
	metaJSON, _ := json.Marshal(newTopic)
	sseEvent := common.BuildSSEEvent(common.SSEEventMeta, string(metaJSON))
	msgChan.StrMessageChan <- sseEvent
}

func SendNewMessageSSE(msgId string, role string, message string, msgChan *common.MsgChan) {
	if msgChan.StrMessageChan == nil {
		return
	}

	newMessage := SSENewMessage{
		Event:     SSEEventNewMessage,
		MessageID: msgId,
		Role:      role,
		Message:   message,
	}
	metaJSON, _ := json.Marshal(newMessage)
	sseEvent := common.BuildSSEEvent(common.SSEEventMeta, string(metaJSON))
	msgChan.StrMessageChan <- sseEvent
}
