// Package executor provides the task execution engine.
package executor

import "errors"

var (
	// ErrQueueFull indicates the task queue is at capacity.
	ErrQueueFull = errors.New("task queue is full")
	// ErrWorkflowNotFound indicates the requested workflow is not registered.
	ErrWorkflowNotFound = errors.New("workflow not found")
	// ErrTaskNotFound indicates the requested task does not exist.
	ErrTaskNotFound = errors.New("task not found")
	// ErrStepNotFound indicates the requested step does not exist in the workflow.
	ErrStepNotFound = errors.New("step not found")
	// ErrTaskNotCancellable indicates the task cannot be cancelled in its current state.
	ErrTaskNotCancellable = errors.New("task cannot be cancelled")
	// ErrInvalidWorkflow indicates the workflow definition is invalid.
	ErrInvalidWorkflow = errors.New("invalid workflow definition")
)
