// Package executor provides the task execution engine.
package executor

// StepResult represents the outcome of a step execution.
type StepResult struct {
	// NextStep is the name of the next step to execute.
	// Empty string means the workflow is complete.
	NextStep string

	// ParallelSteps lists steps to execute in parallel.
	// If non-empty, these run simultaneously before NextStep.
	ParallelSteps []string

	// AsyncCalls lists async operations to initiate.
	// If non-empty, the task enters waiting state.
	AsyncCalls []*AsyncCall

	// ErrorStep is the step to jump to on error.
	// If empty and an error occurs, the task fails.
	ErrorStep string

	// Data to merge into Task.Data for subsequent steps.
	Data map[string]any
}

// IsComplete returns true if the workflow should end.
func (r *StepResult) IsComplete() bool {
	return r.NextStep == "" && len(r.ParallelSteps) == 0 && len(r.AsyncCalls) == 0
}

// HasParallelSteps returns true if parallel execution is required.
func (r *StepResult) HasParallelSteps() bool {
	return len(r.ParallelSteps) > 0
}

// HasAsyncCalls returns true if async operations are required.
func (r *StepResult) HasAsyncCalls() bool {
	return len(r.AsyncCalls) > 0
}
