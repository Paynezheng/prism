// Package executor provides the task execution engine.
package executor

import (
	"context"
	"log/slog"
	"sync"

	"golang.org/x/sync/errgroup"
)

// ParallelContext holds state for parallel step execution.
type ParallelContext struct {
	Task      *Task
	Steps     []string
	NextStep  string
	ErrorStep string
	Results   map[string]*StepResult
	Errors    map[string]error
	mu        sync.Mutex
}

// runParallel executes multiple steps in parallel.
// Returns the first error encountered (if any) and cancels remaining steps.
func runParallel(ctx context.Context, task *Task, steps []string, workflow *Workflow, logger *slog.Logger) (*ParallelContext, error) {
	pc := &ParallelContext{
		Task:    task,
		Steps:   steps,
		Results: make(map[string]*StepResult),
		Errors:  make(map[string]error),
	}

	g, gctx := errgroup.WithContext(ctx)

	for _, stepName := range steps {
		stepName := stepName // Capture for goroutine
		step, ok := workflow.GetStep(stepName)
		if !ok {
			pc.mu.Lock()
			pc.Errors[stepName] = ErrStepNotFound
			pc.mu.Unlock()
			continue
		}

		g.Go(func() error {
			logger.Debug("starting parallel step",
				slog.String("task_id", task.ID),
				slog.String("step", stepName),
			)

			result, err := step.Execute(gctx, task)

			pc.mu.Lock()
			if err != nil {
				pc.Errors[stepName] = err
				logger.Warn("parallel step failed",
					slog.String("task_id", task.ID),
					slog.String("step", stepName),
					slog.String("error", err.Error()),
				)
			} else {
				pc.Results[stepName] = result
				logger.Debug("parallel step completed",
					slog.String("task_id", task.ID),
					slog.String("step", stepName),
				)
			}
			pc.mu.Unlock()

			return err // First error cancels others via errgroup
		})
	}

	// Wait for all steps to complete or first error
	err := g.Wait()

	return pc, err
}

// HasErrors returns true if any parallel step failed.
func (pc *ParallelContext) HasErrors() bool {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	return len(pc.Errors) > 0
}

// MergeResults combines all step results into the task data.
func (pc *ParallelContext) MergeResults() {
	pc.mu.Lock()
	defer pc.mu.Unlock()
	for _, result := range pc.Results {
		if result != nil && result.Data != nil {
			pc.Task.MergeData(result.Data)
		}
	}
}
