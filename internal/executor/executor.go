// Package executor provides the task execution engine.
package executor

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// Config holds executor configuration.
type Config struct {
	WorkerCount int // Number of worker goroutines
	QueueSize   int // Task queue capacity
}

// DefaultConfig returns default executor configuration.
func DefaultConfig() Config {
	return Config{
		WorkerCount: 5,
		QueueSize:   100,
	}
}

// Executor manages workflow execution.
type Executor struct {
	workflows    map[string]*Workflow
	queue        *Queue
	pool         *WorkerPool
	asyncManager *AsyncManager
	store        *TaskStore
	config       Config
	logger       *slog.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	mu     sync.RWMutex
}

// New creates a new task executor.
func New(cfg Config, logger *slog.Logger) *Executor {
	ctx, cancel := context.WithCancel(context.Background())

	e := &Executor{
		workflows: make(map[string]*Workflow),
		queue:     NewQueue(cfg.QueueSize),
		store:     NewTaskStore(),
		config:    cfg,
		logger:    logger,
		ctx:       ctx,
		cancel:    cancel,
	}

	e.pool = NewWorkerPool(cfg.WorkerCount, e.queue, e, logger)
	e.asyncManager = NewAsyncManager(e, logger)

	return e
}

// RegisterWorkflow registers a workflow for task execution.
func (e *Executor) RegisterWorkflow(workflow *Workflow) error {
	if err := workflow.Validate(); err != nil {
		return err
	}

	e.mu.Lock()
	e.workflows[workflow.Name] = workflow
	e.mu.Unlock()

	e.logger.Info("workflow registered",
		slog.String("workflow", workflow.Name),
		slog.String("start_step", workflow.StartStep),
		slog.Int("steps", len(workflow.Steps)),
	)

	return nil
}

// Start launches the worker pool.
func (e *Executor) Start() {
	e.logger.Info("starting executor",
		slog.Int("workers", e.config.WorkerCount),
		slog.Int("queue_size", e.config.QueueSize),
	)
	e.pool.Start(e.ctx)
}

// Submit submits a task for execution.
// Returns immediately. Returns ErrQueueFull if the queue is at capacity.
func (e *Executor) Submit(task *Task) error {
	// Validate workflow exists
	e.mu.RLock()
	workflow, ok := e.workflows[task.Type]
	e.mu.RUnlock()

	if !ok {
		return ErrWorkflowNotFound
	}

	// Set initial step
	task.SetCurrentStep(workflow.StartStep)

	// Store task
	e.store.Save(task)

	// Submit to queue
	if err := e.queue.Submit(task); err != nil {
		return err
	}

	e.logger.Info("task submitted",
		slog.String("task_id", task.ID),
		slog.String("type", task.Type),
		slog.String("trace_id", task.TraceID),
	)

	return nil
}

// requeue adds a task back to the queue for continued execution.
func (e *Executor) requeue(task *Task) error {
	return e.queue.Submit(task)
}

// GetTask returns a task by ID.
func (e *Executor) GetTask(id string) (*Task, error) {
	task, ok := e.store.Get(id)
	if !ok {
		return nil, ErrTaskNotFound
	}
	return task, nil
}

// CancelTask attempts to cancel a task.
func (e *Executor) CancelTask(id string) error {
	task, ok := e.store.Get(id)
	if !ok {
		return ErrTaskNotFound
	}

	if !task.IsCancellable() {
		return ErrTaskNotCancellable
	}

	task.Cancel()
	task.SetStatus(StatusCancelled, e.logger)
	e.asyncManager.CancelPending(id)

	e.logger.Info("task cancelled",
		slog.String("task_id", id),
	)

	return nil
}

// Shutdown gracefully shuts down the executor.
func (e *Executor) Shutdown(timeout time.Duration) error {
	e.logger.Info("shutting down executor",
		slog.Duration("timeout", timeout),
	)

	// Signal workers to stop accepting new work
	e.cancel()

	// Close queue to signal workers
	e.queue.Close()

	// Wait for workers with timeout
	done := make(chan struct{})
	go func() {
		e.pool.Wait()
		close(done)
	}()

	select {
	case <-done:
		e.logger.Info("executor shutdown complete")
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("executor shutdown timed out")
	}
}

// executeTask runs a task through its workflow.
func (e *Executor) executeTask(ctx context.Context, task *Task) {
	// Get workflow
	e.mu.RLock()
	workflow, ok := e.workflows[task.Type]
	e.mu.RUnlock()

	if !ok {
		task.SetError(fmt.Sprintf("workflow %q not found", task.Type))
		task.SetStatus(StatusFailed, e.logger)
		return
	}

	// Set running status
	task.SetStatus(StatusRunning, e.logger)

	// Execute steps until complete, waiting, or error
	for {
		// Check for cancellation
		select {
		case <-ctx.Done():
			if task.GetStatus() != StatusCancelled {
				task.SetStatus(StatusCancelled, e.logger)
			}
			return
		case <-task.Context().Done():
			if task.GetStatus() != StatusCancelled {
				task.SetStatus(StatusCancelled, e.logger)
			}
			return
		default:
		}

		stepName := task.CurrentStep
		if stepName == "" {
			// Workflow complete
			task.SetStatus(StatusCompleted, e.logger)
			return
		}

		step, ok := workflow.GetStep(stepName)
		if !ok {
			task.SetError(fmt.Sprintf("step %q not found", stepName))
			task.SetStatus(StatusFailed, e.logger)
			return
		}

		e.logger.Debug("executing step",
			slog.String("task_id", task.ID),
			slog.String("step", stepName),
		)

		// Execute step
		result, err := step.Execute(task.Context(), task)

		if err != nil {
			e.handleStepError(task, result, err)
			if task.GetStatus() == StatusFailed {
				return
			}
			continue
		}

		// Merge step data
		if result != nil && result.Data != nil {
			task.MergeData(result.Data)
		}

		// Handle result
		if result == nil || result.IsComplete() {
			task.SetCurrentStep("")
			task.SetStatus(StatusCompleted, e.logger)
			return
		}

		// Handle parallel steps
		if result.HasParallelSteps() {
			if err := e.handleParallelSteps(ctx, task, result, workflow); err != nil {
				// Parallel step failed, error handling already done
				if task.GetStatus() == StatusFailed {
					return
				}
			}
			continue
		}

		// Handle async calls
		if result.HasAsyncCalls() {
			// Task enters waiting state, worker is released
			e.asyncManager.Wait(task, result)
			return
		}

		// Sequential: move to next step
		task.SetCurrentStep(result.NextStep)
	}
}

// handleStepError processes a step error.
func (e *Executor) handleStepError(task *Task, result *StepResult, err error) {
	e.logger.Warn("step execution failed",
		slog.String("task_id", task.ID),
		slog.String("step", task.CurrentStep),
		slog.String("error", err.Error()),
	)

	errorStep := ""
	if result != nil {
		errorStep = result.ErrorStep
	}

	if errorStep != "" {
		// Jump to error step
		task.SetCurrentStep(errorStep)
		e.logger.Info("jumping to error step",
			slog.String("task_id", task.ID),
			slog.String("error_step", errorStep),
		)
	} else {
		// Fail the task
		task.SetError(err.Error())
		task.SetStatus(StatusFailed, e.logger)
	}
}

// handleParallelSteps executes parallel steps.
func (e *Executor) handleParallelSteps(ctx context.Context, task *Task, result *StepResult, workflow *Workflow) error {
	e.logger.Info("starting parallel execution",
		slog.String("task_id", task.ID),
		slog.Int("parallel_steps", len(result.ParallelSteps)),
	)

	pc, err := runParallel(ctx, task, result.ParallelSteps, workflow, e.logger)

	// Merge results regardless of errors
	pc.MergeResults()

	if err != nil || pc.HasErrors() {
		if result.ErrorStep != "" {
			task.SetCurrentStep(result.ErrorStep)
			e.logger.Info("parallel execution had errors, jumping to error step",
				slog.String("task_id", task.ID),
				slog.String("error_step", result.ErrorStep),
			)
		} else {
			task.SetError("parallel step execution failed")
			task.SetStatus(StatusFailed, e.logger)
		}
		return err
	}

	// All parallel steps succeeded, move to next step
	task.SetCurrentStep(result.NextStep)
	return nil
}
