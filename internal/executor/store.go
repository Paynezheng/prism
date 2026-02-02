// Package executor provides the task execution engine.
package executor

import "sync"

// TaskStore provides in-memory storage for tasks.
type TaskStore struct {
	tasks map[string]*Task
	mu    sync.RWMutex
}

// NewTaskStore creates a new task store.
func NewTaskStore() *TaskStore {
	return &TaskStore{
		tasks: make(map[string]*Task),
	}
}

// Save stores a task.
func (s *TaskStore) Save(task *Task) {
	s.mu.Lock()
	s.tasks[task.ID] = task
	s.mu.Unlock()
}

// Get retrieves a task by ID.
func (s *TaskStore) Get(id string) (*Task, bool) {
	s.mu.RLock()
	task, ok := s.tasks[id]
	s.mu.RUnlock()
	return task, ok
}

// Delete removes a task by ID.
func (s *TaskStore) Delete(id string) {
	s.mu.Lock()
	delete(s.tasks, id)
	s.mu.Unlock()
}

// Count returns the number of stored tasks.
func (s *TaskStore) Count() int {
	s.mu.RLock()
	count := len(s.tasks)
	s.mu.RUnlock()
	return count
}
