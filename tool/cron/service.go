package cron

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/db"
	"github.com/robfig/cron/v3"
	bolt "go.etcd.io/bbolt"
)

const (
	BucketTasks        = "cron_tasks"
	WorkerCount        = 1
	TaskQueueCap       = 1000
	DefaultExecTimeout = 30 * time.Minute
)

const (
	CommandStorageMove = "storage_move"
	CommandStorageCopy = "storage_copy"
)

type TaskType string

const (
	TaskTypeImmediate TaskType = "immediate"
	TaskTypeOnce      TaskType = "once"
	TaskTypeRecurring TaskType = "recurring"
)

type TaskStatus string

const (
	TaskStatusPending   TaskStatus = "pending"
	TaskStatusRunning   TaskStatus = "running"
	TaskStatusCompleted TaskStatus = "completed"
	TaskStatusFailed    TaskStatus = "failed"
	TaskStatusCancelled TaskStatus = "cancelled"
)

type Service struct {
	cron    *cron.Cron
	indexer *db.BBoltIndexer
	tasks   map[string]*Task
	timers  map[string]*time.Timer
	mu      sync.RWMutex
	line    *common.Pipeline
}

var (
	_serviceInstance *Service
	_serviceMu       sync.Mutex
)

func NewService() (*Service, error) {
	dbPath := filepath.Join(common.GetConfig().Datapath, "idx", "tasks.db")

	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}

	indexer, err := db.NewBBoltIndexer(dbPath, 0600)
	if err != nil {
		return nil, err
	}

	c := cron.New(cron.WithSeconds())
	c.Start()

	line := common.NewPipeline("Cron", TaskQueueCap, WorkerCount)
	line.Open()

	_serviceInstance = &Service{
		cron:    c,
		indexer: indexer,
		tasks:   make(map[string]*Task),
		timers:  make(map[string]*time.Timer),
		line:    line,
	}

	if loadErr := _serviceInstance.loadTasks(); loadErr != nil {
		logger.Error("Failed to load cron tasks", "error", loadErr)
	}

	return _serviceInstance, nil
}

func GetService() *Service {
	_serviceMu.Lock()
	defer _serviceMu.Unlock()

	if _serviceInstance == nil {
		var err error
		_serviceInstance, err = NewService()
		if err != nil {
			return nil
		}
	}
	return _serviceInstance
}

func (s *Service) loadTasks() error {
	return nil
	s.mu.Lock()
	defer s.mu.Unlock()

	rawDB := s.indexer.GetRawDB()
	var needReset []*Task

	err := rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(BucketTasks))
		if bkt == nil {
			// bucket not found, ignore
			return nil
		}

		return bkt.ForEach(func(k, v []byte) error {
			task := &Task{}
			if unmarshalErr := json.Unmarshal(v, task); unmarshalErr != nil {
				logger.Error("Failed to unmarshal task", "error", unmarshalErr)
				return nil
			}

			if task.Status == common.WorkRunning {
				task.Error = ""
				task.UpdatedAt = time.Now().UnixMicro()
				needReset = append(needReset, task)
			}
			s.tasks[task.ID] = task

			t := task // copy task to avoid race condition
			if t.Type == TaskTypeRecurring && t.Status == common.WorkPending {
				entryID, scheduleErr := s.cron.AddFunc(t.Schedule, func() {
					if submitErr := s.submitTask(t); submitErr != nil {
						logger.Error("Failed to submit recurring task", "id", t.ID, "error", submitErr)
					}
				})
				if scheduleErr == nil {
					t.CronEntryID = entryID
					logger.Info("Restored recurring task", "id", t.ID, "name", t.Name)
				} else {
					logger.Error("Failed to restore recurring task", "id", t.ID, "error", scheduleErr)
				}
			} else if t.Type == TaskTypeOnce && t.Status == common.WorkPending {
				executeTime := time.UnixMicro(t.ExecuteAt)
				if executeTime.After(time.Now()) {
					delay := time.Until(executeTime)
					tt := t
					timer := time.AfterFunc(delay, func() {
						if submitErr := s.submitTask(tt); submitErr != nil {
							logger.Error("Failed to submit one-time task", "id", tt.ID, "error", submitErr)
						}
					})
					s.timers[tt.ID] = timer
					logger.Info("Scheduled one-time task", "id", t.ID, "name", t.Name, "executeAt", executeTime)
				} else {
					t.Status = common.WorkFailed
					t.Error = "Execute time has passed"
					needReset = append(needReset, t)
				}
			}
			return nil
		})
	})
	if err != nil {
		return err
	}

	for _, t := range needReset {
		if saveErr := s.SaveTask(t); saveErr != nil {
			logger.Error("Failed to reset task", "id", t.ID, "error", saveErr)
		}
	}
	return nil
}

func (s *Service) CreateImmediateTask(ctx context.Context, name, command, payload string, executor TaskExecutor) (*Task, error) {
	userID, accessCode, err := getUserID(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get user ID: %w", err)
	}
	now := time.Now().UnixMicro()
	task := &Task{
		ID:           generateTaskID(),
		UserID:       userID,
		AccessCode:   accessCode,
		Name:         name,
		Type:         TaskTypeImmediate,
		Status:       common.WorkPending,
		Command:      command,
		Payload:      payload,
		CreatedAt:    now,
		UpdatedAt:    now,
		Saver:        s,
		Executor:     executor,
		ExecutorName: executor.Name(),
	}

	if saveErr := s.SaveTask(task); saveErr != nil {
		return nil, fmt.Errorf("failed to save task: %w", saveErr)
	}

	s.mu.Lock()
	s.tasks[task.ID] = task
	s.mu.Unlock()

	if err := s.submitTask(task); err != nil {
		logger.Error("Failed to submit task", "id", task.ID, "error", err)
	}
	return task, nil
}

func (s *Service) CreateOnceTask(ctx context.Context, name, command, payload string, executeAt time.Time, executor TaskExecutor) (*Task, error) {
	userID, accessCode, err := getUserID(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get user ID: %w", err)
	}
	if executeAt.Before(time.Now()) {
		return nil, fmt.Errorf("executeAt must be in the future, got %s", executeAt.Format(time.RFC3339))
	}
	now := time.Now().UnixMicro()
	task := &Task{
		ID:           generateTaskID(),
		UserID:       userID,
		AccessCode:   accessCode,
		Name:         name,
		Type:         TaskTypeOnce,
		Status:       common.WorkPending,
		Command:      command,
		Payload:      payload,
		ExecuteAt:    executeAt.UnixMicro(),
		CreatedAt:    now,
		UpdatedAt:    now,
		Saver:        s,
		Executor:     executor,
		ExecutorName: executor.Name(),
	}

	if saveErr := s.SaveTask(task); saveErr != nil {
		return nil, fmt.Errorf("failed to save task: %w", saveErr)
	}

	s.mu.Lock()
	s.tasks[task.ID] = task
	delay := time.Until(executeAt)
	tt := task
	timer := time.AfterFunc(delay, func() {
		if submitErr := s.submitTask(tt); submitErr != nil {
			logger.Error("Failed to submit one-time task", "id", tt.ID, "error", submitErr)
		}
	})
	s.timers[task.ID] = timer
	s.mu.Unlock()

	logger.Info("Created one-time task", "id", task.ID, "name", task.Name, "executeAt", executeAt)
	return task, nil
}

func (s *Service) CreateRecurringTask(ctx context.Context, name, command, payload, schedule string, executor TaskExecutor) (*Task, error) {
	userID, accessCode, err := getUserID(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get user ID: %w", err)
	}
	now := time.Now().UnixMicro()
	task := &Task{
		ID:           generateTaskID(),
		UserID:       userID,
		AccessCode:   accessCode,
		Name:         name,
		Type:         TaskTypeRecurring,
		Status:       common.WorkPending,
		Command:      command,
		Payload:      payload,
		Schedule:     schedule,
		CreatedAt:    now,
		UpdatedAt:    now,
		Saver:        s,
		Executor:     executor,
		ExecutorName: executor.Name(),
	}

	if saveErr := s.SaveTask(task); saveErr != nil {
		return nil, fmt.Errorf("failed to save task: %w", saveErr)
	}

	t := task
	entryID, err := s.cron.AddFunc(schedule, func() {
		if submitErr := s.submitTask(t); submitErr != nil {
			logger.Error("Failed to submit recurring task", "id", t.ID, "error", submitErr)
		}
	})
	if err != nil {
		if delErr := s.deleteTaskFromDB(task.ID); delErr != nil {
			logger.Error("Failed to cleanup task after cron registration failure", "id", task.ID, "error", delErr)
		}
		return nil, fmt.Errorf("invalid cron schedule: %w", err)
	}

	task.CronEntryID = entryID
	s.mu.Lock()
	s.tasks[task.ID] = task
	s.mu.Unlock()

	logger.Info("Created recurring task", "id", task.ID, "name", task.Name, "schedule", schedule)
	return task, nil
}

func (s *Service) submitTask(task *Task) error {
	if s.line == nil {
		return errors.New("pipeline not initialized")
	}
	return s.line.AddWork(task, true)
}

func (s *Service) GetTask(taskID string) (*Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	task, exists := s.tasks[taskID]
	if !exists {
		return nil, errors.New("task not found")
	}
	taskCopy := *task
	return &taskCopy, nil
}

func (s *Service) ListTasks() []*Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tasks := make([]*Task, 0, len(s.tasks))
	for _, task := range s.tasks {
		taskCopy := *task
		tasks = append(tasks, &taskCopy)
	}
	return tasks
}

func (s *Service) DeleteTask(taskID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	task, exists := s.tasks[taskID]
	if !exists {
		return errors.New("task not found")
	}

	if task.Type == TaskTypeRecurring && task.CronEntryID != 0 {
		s.cron.Remove(task.CronEntryID)
	}
	if task.Type == TaskTypeOnce {
		if timer, ok := s.timers[task.ID]; ok {
			timer.Stop()
			delete(s.timers, task.ID)
		}
	}

	delete(s.tasks, taskID)
	if delErr := s.deleteTaskFromDB(taskID); delErr != nil {
		return fmt.Errorf("failed to delete task from database: %w", delErr)
	}
	return nil
}

func (s *Service) deleteTaskFromDB(taskID string) error {
	return s.indexer.Delete([]byte(BucketTasks), []byte(taskID))
}

func (s *Service) SaveTask(task *Task) error {
	data, err := json.Marshal(task)
	if err != nil {
		return fmt.Errorf("failed to marshal task: %w", err)
	}
	if task.Type == TaskTypeOnce {
		return nil
	}
	return s.indexer.Add([]byte(BucketTasks), []byte(task.ID), data)
}

func (s *Service) Close() {
	s.mu.Lock()
	for _, timer := range s.timers {
		timer.Stop()
	}
	s.timers = make(map[string]*time.Timer)
	s.mu.Unlock()

	s.line.Close()

	ctx := s.cron.Stop()
	<-ctx.Done()

	if s.indexer != nil {
		s.indexer.Close()
	}
	logger.Info("Cron service stopped")
}

func generateTaskID() string {
	return uuid.New().String()
}

func getUserID(ctx context.Context) (string, string, error) {
	accessCode := ""
	if auth := common.CtxGetAuth(ctx); auth != nil {
		accessCode = auth.(string)
	}
	if accessCode == "" {
		logger.Error("Invalid access code")
		return "", "", errors.New("Invalid access code")
	}
	acc := account.Instance().GetAccount(accessCode)
	if acc == nil {
		logger.Error("Invalid account code")
		return "", "", errors.New("Invalid account code")
	}
	return acc.Fields.ID, accessCode, nil
}

func (t *Task) DoWork() error {
	return t.Executor.ExecuteTask(t)
}

func (task *Task) OnStatus(status common.WorkStatus, err error) {
	task.mu.Lock()
	defer task.mu.Unlock()

	task.LastRunAt = time.Now().UnixMicro()
	task.UpdatedAt = time.Now().UnixMicro()
	task.Status = status
	logger.Info("Task status updated", "id", task.ID, "name", task.Name, "status", status, "error", err)
	if err != nil {
		task.Error = err.Error()
	} else {
		task.Error = ""
	}

	if task.Type == TaskTypeRecurring {
		task.Status = common.WorkPending
		logger.Info("Recurring task execution completed, waiting for next schedule", "id", task.ID, "name", task.Name)
	}

	if err := task.Saver.SaveTask(task); err != nil {
		logger.Error("Failed to save task before execution", "id", task.ID, "error", err)
	}
}
