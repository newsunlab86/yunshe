package cron

import (
	"sync"

	"github.com/newsunlab86/yunshe/common"
	"github.com/robfig/cron/v3"
)

type TaskSaver interface {
	SaveTask(task *Task) error
}

type TaskExecutor interface {
	ExecuteTask(task *Task) error
	Name() string
}

type Task struct {
	ID           string            `json:"id"`
	UserID       string            `json:"userID"`
	AccessCode   string            `json:"accessCode"`
	Name         string            `json:"name"`
	Type         TaskType          `json:"type"`
	ExecutorName string            `json:"executorName"`
	Status       common.WorkStatus `json:"status"`
	Schedule     string            `json:"schedule,omitempty"`
	ExecuteAt    int64             `json:"executeAt,omitempty"`
	Command      string            `json:"command"`
	Payload      string            `json:"payload,omitempty"`
	CreatedAt    int64             `json:"createdAt"`
	UpdatedAt    int64             `json:"updatedAt"`
	LastRunAt    int64             `json:"lastRunAt,omitempty"`
	CompletedAt  int64             `json:"completedAt,omitempty"`
	Error        string            `json:"error,omitempty"`
	CronEntryID  cron.EntryID      `json:"-"`
	Saver        TaskSaver         `json:"-"`
	Executor     TaskExecutor      `json:"-"`
	mu           sync.Mutex        `json:"-"`
}

type CronTask struct {
	common.Object
	Ext Task `json:"Ext"`
}

type ListTasksRequest struct {
	common.ListRequest
}

type CreateTaskRequest struct {
	common.ObjectRequest
	Schedule  string `json:"schedule,omitempty"`
	ExecuteAt string `json:"executeAt,omitempty"`
	Command   string `json:"command"`
	Payload   string `json:"payload,omitempty"`
}
