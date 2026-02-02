// Package executor provides the task execution engine.
package executor

import "fmt"

// Workflow defines a task workflow with named steps.
type Workflow struct {
	Name      string          // Unique workflow name
	StartStep string          // Name of the first step to execute
	Steps     map[string]Step // Step name -> Step implementation
}

// Validate checks that the workflow is properly configured.
func (w *Workflow) Validate() error {
	if w.Name == "" {
		return fmt.Errorf("%w: workflow name is required", ErrInvalidWorkflow)
	}
	if w.StartStep == "" {
		return fmt.Errorf("%w: start step is required", ErrInvalidWorkflow)
	}
	if len(w.Steps) == 0 {
		return fmt.Errorf("%w: at least one step is required", ErrInvalidWorkflow)
	}
	if _, ok := w.Steps[w.StartStep]; !ok {
		return fmt.Errorf("%w: start step %q not found in steps", ErrInvalidWorkflow, w.StartStep)
	}
	return nil
}

// GetStep returns a step by name.
func (w *Workflow) GetStep(name string) (Step, bool) {
	step, ok := w.Steps[name]
	return step, ok
}

// HasStep checks if a step exists in the workflow.
func (w *Workflow) HasStep(name string) bool {
	_, ok := w.Steps[name]
	return ok
}
