// Package server provides the HTTP server implementation.
package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/paynezheng/ai-review-v2/internal/config"
	"github.com/paynezheng/ai-review-v2/internal/executor"
	"github.com/paynezheng/ai-review-v2/internal/webhook"
)

// Server represents the HTTP server.
type Server struct {
	httpServer *http.Server
	config     *config.ServerConfig
	executor   *executor.Executor
	logger     *slog.Logger
	router     http.Handler
	isClosing  atomic.Bool
}

// NewServer creates a new HTTP server instance.
func NewServer(cfg *config.ServerConfig, execCfg *config.ExecutorConfig, webhookCfg webhook.Config, logger *slog.Logger) *Server {
	s := &Server{
		config: cfg,
		logger: logger,
	}

	// Create executor
	s.executor = executor.New(executor.Config{
		WorkerCount: execCfg.WorkerCount,
		QueueSize:   execCfg.QueueSize,
	}, logger)

	// Create router with handlers
	s.router = NewRouter(s, logger, webhookCfg)

	// Configure HTTP server
	s.httpServer = &http.Server{
		Addr:         fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Handler:      s.router,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
	}

	return s
}

// Executor returns the task executor for workflow registration.
func (s *Server) Executor() *executor.Executor {
	return s.executor
}

// Start starts the HTTP server. This method blocks until the server is shut down.
func (s *Server) Start() error {
	// Start the executor
	s.executor.Start()

	s.logger.Info("starting server",
		slog.String("addr", s.httpServer.Addr),
	)
	err := s.httpServer.ListenAndServe()
	if err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("server error: %w", err)
	}
	return nil
}

// Shutdown gracefully shuts down the server with the given timeout.
func (s *Server) Shutdown(timeout time.Duration) error {
	s.isClosing.Store(true)
	s.logger.Info("shutting down server",
		slog.Duration("timeout", timeout),
	)

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// Shutdown HTTP server first (stop accepting new requests)
	if err := s.httpServer.Shutdown(ctx); err != nil {
		return fmt.Errorf("http shutdown error: %w", err)
	}

	// Shutdown executor (wait for running tasks)
	if err := s.executor.Shutdown(timeout); err != nil {
		return fmt.Errorf("executor shutdown error: %w", err)
	}

	s.logger.Info("server shutdown complete")
	return nil
}

// IsClosing returns true if the server is in the process of shutting down.
func (s *Server) IsClosing() bool {
	return s.isClosing.Load()
}
