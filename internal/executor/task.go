// Package executor provides the task execution engine.
package executor

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// TaskStatus represents the current state of a task.
type TaskStatus string

const (
	StatusPending   TaskStatus = "pending"   // Waiting to be executed
	StatusRunning   TaskStatus = "running"   // Currently executing steps
	StatusWaiting   TaskStatus = "waiting"   // Waiting for async results
	StatusCompleted TaskStatus = "completed" // Successfully completed
	StatusFailed    TaskStatus = "failed"    // Execution failed
	StatusCancelled TaskStatus = "cancelled" // Cancelled by user
)

// Task represents a workflow execution instance.
type Task struct {
	ID          string         // Unique identifier (UUID)
	Type        string         // Workflow type name (e.g., "review", "reply")
	Status      TaskStatus     // Current status
	CurrentStep string         // Name of the current step being executed
	Input       map[string]any // Initial input data
	Data        map[string]any // Data passed between steps
	Error       string         // Error message if failed
	CreatedAt   time.Time      // Task creation time
	StartedAt   time.Time      // Execution start time
	FinishedAt  time.Time      // Completion time
	TraceID     string         // Request trace ID for correlation

	ctx    context.Context    // Task context for cancellation
	cancel context.CancelFunc // Cancel function
	mu     sync.RWMutex       // Protects status and data
}

// NewTask creates a new task with the given parameters.
func NewTask(id, taskType, traceID string, input map[string]any) *Task {
	ctx, cancel := context.WithCancel(context.Background())
	return &Task{
		ID:        id,
		Type:      taskType,
		Status:    StatusPending,
		Input:     input,
		Data:      make(map[string]any),
		CreatedAt: time.Now(),
		TraceID:   traceID,
		ctx:       ctx,
		cancel:    cancel,
	}
}

// SetStatus updates the task status with proper locking and logging.
func (t *Task) SetStatus(status TaskStatus, logger *slog.Logger) {
	t.mu.Lock()
	oldStatus := t.Status
	t.Status = status

	switch status {
	case StatusRunning:
		if t.StartedAt.IsZero() {
			t.StartedAt = time.Now()
		}
	case StatusCompleted, StatusFailed, StatusCancelled:
		t.FinishedAt = time.Now()
	}
	t.mu.Unlock()

	if logger != nil {
		logger.Info("task status changed",
			slog.String("task_id", t.ID),
			slog.String("old_status", string(oldStatus)),
			slog.String("new_status", string(status)),
		)
	}
}

// SetCurrentStep updates the current step being executed.
func (t *Task) SetCurrentStep(step string) {
	t.mu.Lock()
	t.CurrentStep = step
	t.mu.Unlock()
}

// GetStatus returns the current task status.
func (t *Task) GetStatus() TaskStatus {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.Status
}

// SetError sets the error message for a failed task.
func (t *Task) SetError(err string) {
	t.mu.Lock()
	t.Error = err
	t.mu.Unlock()
}

// MergeData merges the given data into the task's data map.
func (t *Task) MergeData(data map[string]any) {
	if data == nil {
		return
	}
	t.mu.Lock()
	for k, v := range data {
		t.Data[k] = v
	}
	t.mu.Unlock()
}

// Context returns the task's context for cancellation propagation.
func (t *Task) Context() context.Context {
	return t.ctx
}

// Cancel cancels the task.
func (t *Task) Cancel() {
	t.cancel()
}

// IsCancellable returns true if the task can be cancelled.
func (t *Task) IsCancellable() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.Status == StatusPending || t.Status == StatusRunning || t.Status == StatusWaiting
}

// Clone returns a read-only copy of the task for API responses.
func (t *Task) Clone() Task {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return Task{
		ID:          t.ID,
		Type:        t.Type,
		Status:      t.Status,
		CurrentStep: t.CurrentStep,
		Error:       t.Error,
		CreatedAt:   t.CreatedAt,
		StartedAt:   t.StartedAt,
		FinishedAt:  t.FinishedAt,
		TraceID:     t.TraceID,
	}
}
