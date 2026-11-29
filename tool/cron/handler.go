package cron

import (
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
)

type Handler struct {
}

func NewHandler() *Handler {
	return &Handler{}
}

func (h *Handler) HandleCron(r chi.Router) {
	r.Post("/operations/list", h.ListTasks)
	r.Post("/operations/stat", h.GetTask)
	r.Post("/operations/attributes", h.Mark)
	r.Post("/operations/uploadfile", h.CreateTask)
	r.Post("/operations/deletefile", h.DeleteTask)
}

func (h *Handler) CreateTask(w http.ResponseWriter, r *http.Request) {
	var req CreateTaskRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.Command == "" {
		common.BadRequest(w, fmt.Errorf("command is required"))
		return
	}

	var task *Task
	var err error

	if req.Schedule != "" {
		task, err = GetService().CreateRecurringTask(r.Context(), req.Remote, req.Command, req.Payload, req.Schedule, nil)
	} else if req.ExecuteAt != "" {
		executeTime, parseErr := time.Parse(time.RFC3339, req.ExecuteAt)
		if parseErr != nil {
			common.BadRequest(w, fmt.Errorf("invalid executeAt format, use RFC3339"))
			return
		}
		task, err = GetService().CreateOnceTask(r.Context(), req.Remote, req.Command, req.Payload, executeTime, nil)
	} else {
		task, err = GetService().CreateImmediateTask(r.Context(), req.Remote, req.Command, req.Payload, nil)
	}

	if err != nil {
		logger.Error("Failed to create task", "error", err)
		common.InternalError(w, err)
		return
	}

	common.Success(w, toCronTask(task), "Task created successfully")
}

func (h *Handler) ListTasks(w http.ResponseWriter, r *http.Request) {
	var req ListTasksRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	tasks := GetService().ListTasks()

	var result []CronTask
	for _, t := range tasks {
		result = append(result, toCronTask(t))
	}

	common.Success(w, map[string]interface{}{
		"total": len(result),
		"list":  result,
	}, "")
}

func (h *Handler) GetTask(w http.ResponseWriter, r *http.Request) {
	var req common.ObjectRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.Remote == "" {
		common.BadRequest(w, fmt.Errorf("task id is required"))
		return
	}

	task, err := GetService().GetTask(req.Remote)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	common.Success(w, toCronTask(task), "")
}

func (h *Handler) DeleteTask(w http.ResponseWriter, r *http.Request) {
	var req common.ObjectRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.Remote == "" {
		common.BadRequest(w, fmt.Errorf("task id is required"))
		return
	}

	if err := GetService().DeleteTask(req.Remote); err != nil {
		common.BadRequest(w, err)
		return
	}

	common.Success(w, nil, "Task deleted successfully")
}

func (h *Handler) Mark(w http.ResponseWriter, r *http.Request) {
	var req common.MarkRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.Remote == "" {
		common.BadRequest(w, fmt.Errorf("task id is required"))
		return
	}

	common.Success(w, nil, "Task cancelled successfully")
}

func toCronTask(t *Task) CronTask {
	return CronTask{
		Object: common.Object{
			Name:    t.Name,
			Path:    t.ID,
			ModTime: time.UnixMicro(t.UpdatedAt).Format(time.RFC3339),
		},
		Ext: Task{
			ID:          t.ID,
			Type:        t.Type,
			Status:      t.Status,
			Schedule:    t.Schedule,
			ExecuteAt:   t.ExecuteAt,
			Command:     t.Command,
			Payload:     t.Payload,
			CreatedAt:   t.CreatedAt,
			UpdatedAt:   t.UpdatedAt,
			LastRunAt:   t.LastRunAt,
			CompletedAt: t.CompletedAt,
			Error:       t.Error,
		},
	}
}
