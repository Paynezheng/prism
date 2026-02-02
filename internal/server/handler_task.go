// Package server provides the HTTP server implementation.
package server

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/paynezheng/ai-review-v2/internal/executor"
	"github.com/paynezheng/ai-review-v2/internal/pkg/logger"
	"github.com/paynezheng/ai-review-v2/internal/pkg/traceid"
)

// TaskHandler handles task-related HTTP requests.
type TaskHandler struct {
	executor *executor.Executor
	logger   *slog.Logger
}

// NewTaskHandler creates a new task handler.
func NewTaskHandler(exec *executor.Executor, logger *slog.Logger) *TaskHandler {
	return &TaskHandler{
		executor: exec,
		logger:   logger,
	}
}

// CreateTaskRequest is the request body for task creation.
type CreateTaskRequest struct {
	Workflow string         `json:"workflow"`
	Params   map[string]any `json:"params,omitempty"`
}

// CreateTaskResponse is the response for task creation.
type CreateTaskResponse struct {
	TaskID string `json:"task_id"`
	Status string `json:"status"`
}

// TaskResponse is the response for task status queries.
type TaskResponse struct {
	TaskID      string `json:"task_id"`
	Type        string `json:"type"`
	Status      string `json:"status"`
	CurrentStep string `json:"current_step,omitempty"`
	Error       string `json:"error,omitempty"`
	CreatedAt   string `json:"created_at"`
	StartedAt   string `json:"started_at,omitempty"`
	FinishedAt  string `json:"finished_at,omitempty"`
}

// ErrorResponse is the standard error response.
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message,omitempty"`
}

// CreateTask handles POST /api/v1/tasks
func (h *TaskHandler) CreateTask(w http.ResponseWriter, r *http.Request) {
	// Parse request body
	var req CreateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid_request", "failed to parse request body")
		return
	}

	if req.Workflow == "" {
		h.writeError(w, http.StatusBadRequest, "invalid_request", "workflow is required")
		return
	}

	// Get trace ID from context
	traceID := logger.TraceIDFromContext(r.Context())

	// Create task
	taskID := traceid.Generate() // Generate unique task ID
	task := executor.NewTask(taskID, req.Workflow, traceID, req.Params)

	// Submit to executor
	if err := h.executor.Submit(task); err != nil {
		switch err {
		case executor.ErrQueueFull:
			h.writeError(w, http.StatusServiceUnavailable, "queue_full", "task queue is full, please retry later")
		case executor.ErrWorkflowNotFound:
			h.writeError(w, http.StatusBadRequest, "workflow_not_found", "workflow does not exist")
		default:
			h.logger.Error("failed to submit task",
				slog.String("task_id", taskID),
				slog.String("error", err.Error()),
			)
			h.writeError(w, http.StatusInternalServerError, "internal_error", "failed to submit task")
		}
		return
	}

	h.logger.Info("task created",
		slog.String("task_id", taskID),
		slog.String("workflow", req.Workflow),
		slog.String("trace_id", traceID),
	)

	// Return 202 Accepted
	resp := CreateTaskResponse{
		TaskID: taskID,
		Status: string(executor.StatusPending),
	}
	h.writeJSON(w, http.StatusAccepted, resp)
}

// GetTask handles GET /api/v1/tasks/{taskId}
func (h *TaskHandler) GetTask(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskId")
	if taskID == "" {
		h.writeError(w, http.StatusBadRequest, "invalid_request", "task ID is required")
		return
	}

	task, err := h.executor.GetTask(taskID)
	if err != nil {
		if err == executor.ErrTaskNotFound {
			h.writeError(w, http.StatusNotFound, "task_not_found", "task does not exist")
		} else {
			h.writeError(w, http.StatusInternalServerError, "internal_error", "failed to get task")
		}
		return
	}

	clone := task.Clone()
	resp := TaskResponse{
		TaskID:      clone.ID,
		Type:        clone.Type,
		Status:      string(clone.Status),
		CurrentStep: clone.CurrentStep,
		Error:       clone.Error,
		CreatedAt:   clone.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
	if !clone.StartedAt.IsZero() {
		resp.StartedAt = clone.StartedAt.Format("2006-01-02T15:04:05Z07:00")
	}
	if !clone.FinishedAt.IsZero() {
		resp.FinishedAt = clone.FinishedAt.Format("2006-01-02T15:04:05Z07:00")
	}

	h.writeJSON(w, http.StatusOK, resp)
}

// CancelTask handles DELETE /api/v1/tasks/{taskId}
func (h *TaskHandler) CancelTask(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskId")
	if taskID == "" {
		h.writeError(w, http.StatusBadRequest, "invalid_request", "task ID is required")
		return
	}

	if err := h.executor.CancelTask(taskID); err != nil {
		switch err {
		case executor.ErrTaskNotFound:
			h.writeError(w, http.StatusNotFound, "task_not_found", "task does not exist")
		case executor.ErrTaskNotCancellable:
			h.writeError(w, http.StatusConflict, "task_not_cancellable", "task cannot be cancelled in current state")
		default:
			h.writeError(w, http.StatusInternalServerError, "internal_error", "failed to cancel task")
		}
		return
	}

	task, _ := h.executor.GetTask(taskID)
	clone := task.Clone()
	resp := TaskResponse{
		TaskID:     clone.ID,
		Type:       clone.Type,
		Status:     string(clone.Status),
		CreatedAt:  clone.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		FinishedAt: clone.FinishedAt.Format("2006-01-02T15:04:05Z07:00"),
	}

	h.logger.Info("task cancelled",
		slog.String("task_id", taskID),
	)

	h.writeJSON(w, http.StatusOK, resp)
}

// writeJSON writes a JSON response.
func (h *TaskHandler) writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		h.logger.Error("failed to encode response", slog.String("error", err.Error()))
	}
}

// writeError writes an error response.
func (h *TaskHandler) writeError(w http.ResponseWriter, status int, errorCode, message string) {
	resp := ErrorResponse{
		Error:   errorCode,
		Message: message,
	}
	h.writeJSON(w, status, resp)
}
