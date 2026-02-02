// Package server provides the HTTP server implementation.
package server

import (
	"log/slog"
	"net/http"

	"github.com/paynezheng/ai-review-v2/internal/webhook"
)

// NewRouter creates a new HTTP router with all routes registered.
func NewRouter(s *Server, logger *slog.Logger, webhookCfg webhook.Config) http.Handler {
	mux := http.NewServeMux()

	// Health check endpoints
	mux.HandleFunc("GET /health", healthHandler())
	mux.HandleFunc("GET /ready", readyHandler(s))

	// Task endpoints
	taskHandler := NewTaskHandler(s.executor, logger)
	mux.HandleFunc("POST /api/v1/tasks", taskHandler.CreateTask)
	mux.HandleFunc("GET /api/v1/tasks/{taskId}", taskHandler.GetTask)
	mux.HandleFunc("DELETE /api/v1/tasks/{taskId}", taskHandler.CancelTask)

	// Webhook endpoint
	webhookHandler := NewWebhookHandler(webhookCfg, logger)
	mux.Handle("POST /webhook", webhookHandler)

	// Root handler for basic connectivity test
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})

	// Apply middleware chain: recovery -> traceID -> accessLog -> handler
	var handler http.Handler = mux
	handler = accessLogMiddleware(logger, handler)
	handler = traceIDMiddleware(handler)
	handler = recoveryMiddleware(logger, handler)

	return handler
}
