package cron

import "errors"

var (
	ErrServiceNotInitialized = errors.New("cron service not initialized")
	ErrTaskNotFound          = errors.New("task not found")
	ErrInvalidSchedule       = errors.New("invalid cron schedule expression")
	ErrTaskAlreadyCompleted  = errors.New("task already completed or cancelled")
)
