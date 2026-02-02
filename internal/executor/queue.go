// Package executor provides the task execution engine.
package executor

// Queue provides a bounded, non-blocking task queue.
type Queue struct {
	tasks chan *Task
	size  int
}

// NewQueue creates a new task queue with the given capacity.
func NewQueue(size int) *Queue {
	return &Queue{
		tasks: make(chan *Task, size),
		size:  size,
	}
}

// Submit adds a task to the queue.
// Returns ErrQueueFull if the queue is at capacity.
func (q *Queue) Submit(task *Task) error {
	select {
	case q.tasks <- task:
		return nil
	default:
		return ErrQueueFull
	}
}

// Tasks returns the channel for consuming tasks.
func (q *Queue) Tasks() <-chan *Task {
	return q.tasks
}

// Close closes the queue channel.
func (q *Queue) Close() {
	close(q.tasks)
}

// Len returns the current number of tasks in the queue.
func (q *Queue) Len() int {
	return len(q.tasks)
}

// Cap returns the queue capacity.
func (q *Queue) Cap() int {
	return q.size
}
