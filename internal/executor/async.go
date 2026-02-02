// Package executor provides the task execution engine.
package executor

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// AsyncCall represents an asynchronous operation to be executed.
type AsyncCall struct {
	ID      string                                 // Unique identifier for this call
	Timeout time.Duration                          // Timeout for the call (0 = no timeout)
	Handler func(ctx context.Context) (any, error) // The async operation to execute
}

// AsyncManager manages pending async operations and task resumption.
type AsyncManager struct {
	pending  map[string]*PendingTask
	executor *Executor
	logger   *slog.Logger
	mu       sync.RWMutex
}

// PendingTask tracks a task waiting for async results.
type PendingTask struct {
	Task      *Task
	Calls     []*AsyncCall
	NextStep  string
	ErrorStep string
	Remaining int32
	Results   map[string]any
	Errors    map[string]error
	mu        sync.Mutex
}

// NewAsyncManager creates a new async manager.
func NewAsyncManager(executor *Executor, logger *slog.Logger) *AsyncManager {
	return &AsyncManager{
		pending:  make(map[string]*PendingTask),
		executor: executor,
		logger:   logger,
	}
}

// Wait puts a task in waiting state and starts async calls.
func (m *AsyncManager) Wait(task *Task, result *StepResult) {
	pt := &PendingTask{
		Task:      task,
		Calls:     result.AsyncCalls,
		NextStep:  result.NextStep,
		ErrorStep: result.ErrorStep,
		Remaining: int32(len(result.AsyncCalls)),
		Results:   make(map[string]any),
		Errors:    make(map[string]error),
	}

	m.mu.Lock()
	m.pending[task.ID] = pt
	m.mu.Unlock()

	task.SetStatus(StatusWaiting, m.logger)

	m.logger.Info("task entering wait state",
		slog.String("task_id", task.ID),
		slog.Int("async_calls", len(result.AsyncCalls)),
	)

	// Start all async calls
	for _, call := range result.AsyncCalls {
		go m.executeCall(task.ID, call)
	}
}

// executeCall runs a single async call with timeout.
func (m *AsyncManager) executeCall(taskID string, call *AsyncCall) {
	ctx := context.Background()
	if call.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, call.Timeout)
		defer cancel()
	}

	m.logger.Debug("starting async call",
		slog.String("task_id", taskID),
		slog.String("call_id", call.ID),
		slog.Duration("timeout", call.Timeout),
	)

	result, err := call.Handler(ctx)
	m.onCallComplete(taskID, call.ID, result, err)
}

// onCallComplete handles the completion of an async call.
func (m *AsyncManager) onCallComplete(taskID, callID string, result any, err error) {
	m.mu.RLock()
	pt, ok := m.pending[taskID]
	m.mu.RUnlock()

	if !ok {
		// Task already completed/cancelled, ignore late result
		m.logger.Debug("ignoring late async result",
			slog.String("task_id", taskID),
			slog.String("call_id", callID),
		)
		return
	}

	// Check if task was already cancelled
	if pt.Task.GetStatus() == StatusCancelled {
		m.logger.Debug("ignoring async result for cancelled task",
			slog.String("task_id", taskID),
			slog.String("call_id", callID),
		)
		return
	}

	// Record result
	pt.mu.Lock()
	if err != nil {
		pt.Errors[callID] = err
		m.logger.Warn("async call failed",
			slog.String("task_id", taskID),
			slog.String("call_id", callID),
			slog.String("error", err.Error()),
		)
	} else {
		pt.Results[callID] = result
		m.logger.Debug("async call completed",
			slog.String("task_id", taskID),
			slog.String("call_id", callID),
		)
	}
	pt.mu.Unlock()

	// Check if all calls are complete
	remaining := atomic.AddInt32(&pt.Remaining, -1)
	if remaining == 0 {
		m.resumeTask(pt)
	}
}

// resumeTask resumes execution after all async calls complete.
func (m *AsyncManager) resumeTask(pt *PendingTask) {
	m.mu.Lock()
	delete(m.pending, pt.Task.ID)
	m.mu.Unlock()

	// Check for errors
	pt.mu.Lock()
	hasErrors := len(pt.Errors) > 0
	pt.mu.Unlock()

	if hasErrors {
		if pt.ErrorStep != "" {
			// Jump to error step
			pt.Task.SetCurrentStep(pt.ErrorStep)
			m.logger.Info("async calls had errors, jumping to error step",
				slog.String("task_id", pt.Task.ID),
				slog.String("error_step", pt.ErrorStep),
			)
		} else {
			// Fail the task
			pt.Task.SetError("async call failed")
			pt.Task.SetStatus(StatusFailed, m.logger)
			return
		}
	} else {
		// Set next step
		pt.Task.SetCurrentStep(pt.NextStep)
	}

	// Merge async results into task data
	pt.mu.Lock()
	for k, v := range pt.Results {
		pt.Task.Data["async_"+k] = v
	}
	pt.mu.Unlock()

	// Re-queue task for continued execution
	m.logger.Info("resuming task after async completion",
		slog.String("task_id", pt.Task.ID),
		slog.String("next_step", pt.Task.CurrentStep),
	)

	if err := m.executor.requeue(pt.Task); err != nil {
		m.logger.Error("failed to requeue task",
			slog.String("task_id", pt.Task.ID),
			slog.String("error", err.Error()),
		)
		pt.Task.SetError("failed to resume after async completion")
		pt.Task.SetStatus(StatusFailed, m.logger)
	}
}

// CancelPending cancels all pending async operations for a task.
func (m *AsyncManager) CancelPending(taskID string) {
	m.mu.Lock()
	delete(m.pending, taskID)
	m.mu.Unlock()
}
