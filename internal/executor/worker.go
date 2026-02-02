// Package executor provides the task execution engine.
package executor

import (
	"context"
	"log/slog"
	"sync"
)

// WorkerPool manages a pool of worker goroutines.
type WorkerPool struct {
	workers int
	queue   *Queue
	exec    *Executor
	logger  *slog.Logger
	wg      sync.WaitGroup
}

// NewWorkerPool creates a new worker pool.
func NewWorkerPool(workers int, queue *Queue, exec *Executor, logger *slog.Logger) *WorkerPool {
	return &WorkerPool{
		workers: workers,
		queue:   queue,
		exec:    exec,
		logger:  logger,
	}
}

// Start launches all worker goroutines.
func (p *WorkerPool) Start(ctx context.Context) {
	for i := 0; i < p.workers; i++ {
		p.wg.Add(1)
		go p.worker(ctx, i)
	}
}

// Wait blocks until all workers have stopped.
func (p *WorkerPool) Wait() {
	p.wg.Wait()
}

// worker is the main loop for a single worker.
func (p *WorkerPool) worker(ctx context.Context, id int) {
	defer p.wg.Done()

	p.logger.Debug("worker started", slog.Int("worker_id", id))

	for {
		select {
		case task, ok := <-p.queue.Tasks():
			if !ok {
				// Queue closed, exit worker
				p.logger.Debug("worker stopping, queue closed", slog.Int("worker_id", id))
				return
			}
			p.processTask(ctx, id, task)
		case <-ctx.Done():
			p.logger.Debug("worker stopping, context cancelled", slog.Int("worker_id", id))
			return
		}
	}
}

// processTask executes a single task with panic recovery.
func (p *WorkerPool) processTask(ctx context.Context, workerID int, task *Task) {
	defer func() {
		if r := recover(); r != nil {
			p.logger.Error("worker panic recovered",
				slog.Int("worker_id", workerID),
				slog.String("task_id", task.ID),
				slog.Any("panic", r),
			)
			task.SetError("internal error: panic during execution")
			task.SetStatus(StatusFailed, p.logger)
		}
	}()

	p.logger.Debug("worker processing task",
		slog.Int("worker_id", workerID),
		slog.String("task_id", task.ID),
		slog.String("task_type", task.Type),
	)

	p.exec.executeTask(ctx, task)
}
