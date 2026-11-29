package robot

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/go-chi/chi/v5"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/dasheng/channel"
	"github.com/newsunlab86/yunshe/dasheng/session"
)

type WebChatProxy struct {
	config *common.WebChatConfig
}

type WebChatReq struct {
	ToolId   string `json:"tid"`
	TaskId   string `json:"task_id"`
	Prompt   string `json:"prompt"`
	FileData []byte `json:"file"`
}

type ChatMessageExt struct {
	Title        string `json:"title"`
	MessageCount int    `json:"message_count"`
}

type ChatMessage struct {
	common.Object
	Ext ChatMessageExt `json:"Ext"`
}

type RenametaskReq struct {
	common.MoveFileRequest
	Ext ChatMessageExt `json:"Ext"`
}

func NewWebChatProxy(c *common.WebChatConfig) *WebChatProxy {
	return &WebChatProxy{config: c}
}

func (p *WebChatProxy) SessionHandler(r chi.Router) {
	r.Post("/list", p.HandlerList)
	r.Post("/movefile", p.HandlerRename)   // rename task
	r.Post("/deletefile", p.HandlerDelete) // delete message
	r.Post("/purge", p.HandlerPurge)       // delete task
	r.Post("/stat", p.HandlerStat)         // get task or message stat
	r.Post("/attributes", p.HandlerAttributes)

	r.Post("/search", p.HandlerSearch)
}

func (p *WebChatProxy) Handler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req WebChatReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		logger.ErrorCtx(ctx, "Error reading request body", "err", err)
		http.Error(w, "Error reading request body", http.StatusInternalServerError)
		return
	}

	if req.Prompt == "" && len(req.FileData) == 0 {
		http.Error(w, "Missing prompt parameter", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported!", http.StatusInternalServerError)
		return
	}

	accessCode := ""
	if auth := common.CtxGetAuth(ctx); auth != nil {
		accessCode = auth.(string)
	}
	if accessCode == "" {
		logger.ErrorCtx(ctx, "Invalid access code")
		http.Error(w, "Invalid access code!", http.StatusInternalServerError)
		return
	}

	account := account.Instance().GetAccount(accessCode)
	web := channel.NewWeb(account, req.ToolId, req.TaskId, req.Prompt, req.FileData, w, flusher)
	if web == nil {
		logger.Error("Create web chat error")
		http.Error(w, "Create web chat error!", http.StatusInternalServerError)
		return
	}
	web.Exec()
}

func (p *WebChatProxy) HandlerList(w http.ResponseWriter, r *http.Request) {
	var req common.ListRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	req.Fs = strings.TrimSuffix(req.Fs, ":")

	acc, err := p.getAccount(r)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	taskID, messageID := parseRemote(req.Remote)
	var objects *[]ChatMessage
	var total int
	if taskID != "task:" && messageID == "" { // list messages
		objects, total, err = p.listLastMessages(acc, taskID, &req)
		if err != nil {
			common.InternalError(w, err)
			return
		}
	} else if taskID == "task:" { // list tasks
		objects, total, err = p.listTasks(acc, &req)
		if err != nil {
			common.InternalError(w, err)
			return
		}

	}
	common.Success(w, map[string]interface{}{
		"total": total,
		"list":  objects,
	}, "List objects successfully")

}

func (p *WebChatProxy) listTasks(acc *account.Account, req *common.ListRequest) (*[]ChatMessage, int, error) {
	tool := acc.GetTool(req.Fs)
	if tool == nil {
		return nil, 0, errors.New("tool not found")
	}

	tasks, total, err := session.ListTasks(acc, tool, req.Offset, req.Limit, "update_time", true)
	if err != nil {
		return nil, 0, err
	}

	objects := make([]ChatMessage, 0, len(tasks))
	for _, t := range tasks {
		objects = append(objects, ChatMessage{
			Object: common.Object{
				IsBucket: false,
				IsDir:    true,
				Size:     0,
				MimeType: "newsun/task",
				ModTime:  time.UnixMicro(t.UpdateTime).Format(time.RFC3339),
				Name:     t.ID,
				Path:     t.ID,
			},
			Ext: ChatMessageExt{
				Title:        t.Name,
				MessageCount: 34,
			},
		})
	}

	return &objects, total, nil
}

func (p *WebChatProxy) listLastMessages(acc *account.Account, taskID string, req *common.ListRequest) (*[]ChatMessage, int, error) {
	var messages []*session.MessageFields
	var total int
	var err error

	tool := acc.GetTool(req.Fs)
	if tool == nil {
		return nil, 0, errors.New("tool not found")
	}

	if taskID == "" {
		messages, total, err = session.ListLatestMessages(acc, tool, req.Offset, req.Limit)
	} else {
		sess, err := p.getSession(acc, tool.Name, taskID)
		if err != nil {
			return nil, 0, errors.New("session not found")
		}
		messages, total, err = sess.ListMessagesByTask(req.Offset, req.Limit)
	}

	if err != nil {
		return nil, 0, err
	}

	objects := make([]ChatMessage, 0, len(messages))
	for _, t := range messages {
		objects = append(objects, ChatMessage{
			Object: common.Object{
				IsBucket: false,
				IsDir:    false,
				Size:     0,
				MimeType: "newsun/message",
				ModTime:  time.UnixMicro(t.UpdateTime).Format(time.RFC3339),
				Name:     t.ID + ".md",
				Path:     t.TaskID + "/" + t.ID + ".md",
			},
			Ext: ChatMessageExt{
				Title: "",
			},
		})
	}

	return &objects, total, nil
}

func (p *WebChatProxy) HandlerRename(w http.ResponseWriter, r *http.Request) {
	var req RenametaskReq
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	req.SrcFS = strings.TrimSuffix(req.SrcFS, ":")
	oldtaskID, _ := parseRemote(req.SrcRemote)
	if oldtaskID == "" || req.Ext.Title == "" {
		common.BadRequest(w, fmt.Errorf("task ID and new name are required"))
		return
	}

	acc, err := p.getAccount(r)
	if err != nil {
		common.InternalError(w, err)
		return
	}
	sess, err := p.getSession(acc, req.SrcFS, req.SrcRemote)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	err = sess.UpdateTask(req.Ext.Title)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, nil, "task renamed successfully")
}

func (p *WebChatProxy) HandlerDelete(w http.ResponseWriter, r *http.Request) {
	var req common.ObjectRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	req.Fs = strings.TrimSuffix(req.Fs, ":")
	_, messageID := parseRemote(req.Remote)
	if messageID == "" {
		common.BadRequest(w, fmt.Errorf("task ID and message ID are required"))
		return
	}

	acc, err := p.getAccount(r)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	sess, err := p.getSession(acc, req.Fs, req.Remote)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	err = sess.DeleteMessage(messageID) // delete message, no need task id
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, nil, "Message deleted successfully")
}

func (p *WebChatProxy) HandlerPurge(w http.ResponseWriter, r *http.Request) {
	var req common.ObjectRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	acc, err := p.getAccount(r)
	if err != nil {
		common.InternalError(w, err)
		return
	}
	sess, err := p.getSession(acc, req.Fs, req.Remote)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	err = sess.DeleteTask()
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, nil, "task deleted successfully")
}

func (p *WebChatProxy) HandlerStat(w http.ResponseWriter, r *http.Request) {
	var req common.ObjectRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	taskID, messageID := parseRemote(req.Remote)
	if taskID == "" {
		common.BadRequest(w, fmt.Errorf("task ID is required"))
		return
	}

	acc, err := p.getAccount(r)
	if err != nil {
		common.InternalError(w, err)
		return
	}
	sess, err := p.getSession(acc, req.Fs, req.Remote)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	if messageID == "" { // get task info
		task, err := sess.GetTaskByID()
		if err != nil {
			common.InternalError(w, err)
			return
		}
		common.Success(w, map[string]interface{}{
			"item": task,
		}, "Get task info successfully")
	} else {
		msg, err := sess.GetMessageByID(messageID)
		if err != nil {
			common.InternalError(w, err)
			return
		}
		common.Success(w, map[string]interface{}{
			"item": msg,
		}, "Get message info successfully")
	}
}

func (p *WebChatProxy) HandlerAttributes(w http.ResponseWriter, r *http.Request) {
	var req common.MarkRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.Fs == "" || req.Remote == "" {
		common.BadRequest(w, fmt.Errorf("Invalidate parameter."))
		return
	}

	taskID, messageID := parseRemote(req.Remote)
	if taskID == "" {
		common.BadRequest(w, fmt.Errorf("task ID is required"))
		return
	}

	acc, err := p.getAccount(r)
	if err != nil {
		common.InternalError(w, err)
		return
	}
	sess, err := p.getSession(acc, req.Fs, req.Remote)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	if req.Flags[0] == "approved" || req.Flags[0] == "rejected" {
		err = sess.Approval(req.Flags)
		if err != nil {
			common.InternalError(w, err)
			return
		}
	} else if req.Flags[0] == "canceled" {
		err = sess.Cancel(messageID, req.Flags)
		if err != nil {
			common.InternalError(w, err)
			return
		}
	} else {
		common.InternalError(w, fmt.Errorf("invalidate flags: %v", req.Flags...))
		return
	}

	common.Success(w, nil, "Approval sent successfully")
}

func (p *WebChatProxy) HandlerSearch(w http.ResponseWriter, r *http.Request) {
	var req common.ListRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	acc, err := p.getAccount(r)
	if err != nil {
		common.InternalError(w, err)
		return
	}
	sess, err := p.getSession(acc, req.Fs, req.Remote)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	keyword := req.Remote

	messages, total, err := sess.SearchMessages(keyword, req.Offset, req.Limit)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, map[string]interface{}{
		"total": total,
		"list":  messages,
	}, "Search messages successfully")
}

func (p *WebChatProxy) getAccount(r *http.Request) (*account.Account, error) {
	ctx := r.Context()
	accessCode := ""
	if auth := common.CtxGetAuth(ctx); auth != nil {
		accessCode = auth.(string)
	}
	if accessCode == "" {
		return nil, fmt.Errorf("invalid access code")
	}

	acc := account.Instance().GetAccount(accessCode)
	if acc == nil || acc.Fields == nil {
		return nil, fmt.Errorf("account not found")
	}

	return acc, nil
}

func (p *WebChatProxy) getSession(acc *account.Account, toolID string, remote string) (*session.UserTask[*schema.Message], error) {
	tool := acc.GetTool(strings.TrimSuffix(toolID, ":"))
	if tool == nil {
		return nil, fmt.Errorf("tool %s not found", toolID)
	}
	taskID, _ := parseRemote(remote)
	if taskID == "" {
		return nil, fmt.Errorf("task ID is required")
	}
	session, err := session.GetSession(acc, tool, taskID)
	if err != nil {
		return nil, err
	}
	return session, nil
}

func parseRemote(remote string) (string, string) {
	// taskID/messageID
	if remote == "" {
		return "", ""
	}
	remote = strings.TrimPrefix(remote, "/")
	remote = strings.TrimSuffix(remote, "/")
	remotes := strings.Split(remote, "/")
	if len(remotes) <= 1 {
		return remote, ""
	}
	return remotes[0], remotes[1]
}
