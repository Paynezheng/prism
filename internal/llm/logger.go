// Package llm provides LLM client interfaces and implementations.
package llm

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

// Logger wraps slog.Logger for LLM usage logging.
type Logger struct {
	logger *slog.Logger
	file   *os.File
}

// NewLogger creates a dedicated LLM logger writing to the specified file.
func NewLogger(logFile string) (*Logger, error) {
	// Ensure directory exists
	dir := filepath.Dir(logFile)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}

	file, err := os.OpenFile(logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return nil, err
	}

	handler := slog.NewJSONHandler(file, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})

	return &Logger{
		logger: slog.New(handler),
		file:   file,
	}, nil
}

// Close closes the log file.
func (l *Logger) Close() error {
	if l.file != nil {
		return l.file.Close()
	}
	return nil
}

// LogRequest logs an LLM request completion.
func (l *Logger) LogRequest(req *Request, resp *Response, err error) {
	if l.logger == nil {
		return
	}

	status := "success"
	if err != nil {
		status = "error"
	}

	attrs := []slog.Attr{
		slog.String("request_id", req.ID),
		slog.String("provider", req.Provider),
		slog.String("model", req.Model),
		slog.String("task_id", req.TaskID),
		slog.String("task_type", req.TaskType),
		slog.String("prompt_summary", req.PromptSummary()),
		slog.String("status", status),
	}

	if resp != nil {
		attrs = append(attrs,
			slog.Int("prompt_tokens", resp.Usage.PromptTokens),
			slog.Int("completion_tokens", resp.Usage.CompletionTokens),
			slog.Int("total_tokens", resp.Usage.TotalTokens),
			slog.Int64("duration_ms", resp.DurationMs),
			slog.String("finish_reason", resp.FinishReason),
		)
	}

	if err != nil {
		attrs = append(attrs, slog.String("error", err.Error()))
	}

	l.logger.LogAttrs(nil, slog.LevelInfo, "llm_request", attrs...)
}

// LogStats logs aggregated statistics.
func (l *Logger) LogStats(stats map[StatsKey]*StatsValue) {
	if l.logger == nil {
		return
	}

	for key, value := range stats {
		avgDuration := int64(0)
		if value.RequestCount > 0 {
			avgDuration = value.TotalDurationMs / value.RequestCount
		}

		l.logger.LogAttrs(nil, slog.LevelInfo, "llm_stats_summary",
			slog.String("provider", key.Provider),
			slog.String("model", key.Model),
			slog.String("task_type", key.TaskType),
			slog.Int64("request_count", value.RequestCount),
			slog.Int64("prompt_tokens", value.PromptTokens),
			slog.Int64("completion_tokens", value.CompletionTokens),
			slog.Int64("total_tokens", value.TotalTokens),
			slog.Int64("error_count", value.ErrorCount),
			slog.Int64("avg_duration_ms", avgDuration),
		)
	}
}

// NewNopLogger creates a no-op logger (for testing).
func NewNopLogger() *Logger {
	return &Logger{
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		file:   nil,
	}
}
