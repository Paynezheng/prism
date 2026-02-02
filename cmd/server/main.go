// Package main is the entry point for the HTTP server.
package main

import (
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/paynezheng/ai-review-v2/internal/config"
	"github.com/paynezheng/ai-review-v2/internal/pkg/logger"
	"github.com/paynezheng/ai-review-v2/internal/server"
	"github.com/paynezheng/ai-review-v2/internal/webhook"
)

func main() {
	// Parse command line flags
	configPath := flag.String("config", "", "path to config file")
	flag.Parse()

	// Load configuration
	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("failed to load config", slog.String("error", err.Error()))
		os.Exit(1)
	}

	// Create logger
	log := logger.New(cfg.Log.Level, cfg.Log.Format)
	log.Info("configuration loaded",
		slog.String("host", cfg.Server.Host),
		slog.Int("port", cfg.Server.Port),
		slog.String("log_level", cfg.Log.Level),
		slog.Int("worker_count", cfg.Executor.WorkerCount),
		slog.Int("queue_size", cfg.Executor.QueueSize),
	)

	// Create webhook config
	webhookCfg := webhook.Config{
		GitLabSecret: os.Getenv("GITLAB_WEBHOOK_SECRET"),
		GitHubSecret: os.Getenv("GITHUB_WEBHOOK_SECRET"),
	}

	// Create server with executor config
	srv := server.NewServer(&cfg.Server, &cfg.Executor, webhookCfg, log.Logger)

	// Register all workflows (demo, serial, parallel, mixed, async)
	registerAllWorkflows(srv, cfg)

	// Setup signal handler for graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	// Start server in goroutine
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Start()
	}()

	// Wait for shutdown signal or server error
	select {
	case sig := <-sigCh:
		log.Info("received shutdown signal",
			slog.String("signal", sig.String()),
		)
	case err := <-errCh:
		if err != nil {
			log.Error("server error", slog.String("error", err.Error()))
			os.Exit(1)
		}
		return
	}

	// Graceful shutdown
	log.Info("initiating graceful shutdown",
		slog.Duration("timeout", cfg.Server.ShutdownTimeout),
	)
	if err := srv.Shutdown(cfg.Server.ShutdownTimeout); err != nil {
		log.Error("shutdown error", slog.String("error", err.Error()))
		os.Exit(1)
	}

	log.Info("server stopped gracefully")
}
