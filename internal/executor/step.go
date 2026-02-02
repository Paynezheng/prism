// Package executor provides the task execution engine.
package executor

import "context"

// Step defines the interface for workflow steps.
type Step interface {
	// Name returns the unique name of this step within a workflow.
	Name() string

	// Execute runs the step logic.
	// The context carries cancellation signals.
	// The task contains current state and data.
	// Returns a StepResult indicating the next action, or an error.
	Execute(ctx context.Context, task *Task) (*StepResult, error)
}

// StepFunc is a function adapter for the Step interface.
type StepFunc struct {
	name string
	fn   func(ctx context.Context, task *Task) (*StepResult, error)
}

// NewStepFunc creates a Step from a function.
func NewStepFunc(name string, fn func(ctx context.Context, task *Task) (*StepResult, error)) *StepFunc {
	return &StepFunc{name: name, fn: fn}
}

// Name returns the step name.
func (s *StepFunc) Name() string {
	return s.name
}

// Execute runs the step function.
func (s *StepFunc) Execute(ctx context.Context, task *Task) (*StepResult, error) {
	return s.fn(ctx, task)
}
