// Package server provides the HTTP server implementation.
package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/paynezheng/ai-review-v2/internal/pkg/logger"
	"github.com/paynezheng/ai-review-v2/internal/pkg/traceid"
)

const (
	// HeaderRequestID is the HTTP header for request/trace ID.
	HeaderRequestID = "X-Request-ID"
)

// traceIDMiddleware adds trace ID to request context and response header.
func traceIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Try to get trace ID from request header
		traceID := traceid.Validate(r.Header.Get(HeaderRequestID))
		if traceID == "" {
			// Generate new trace ID if not provided or invalid
			traceID = traceid.Generate()
		}

		// Add trace ID to response header
		w.Header().Set(HeaderRequestID, traceID)

		// Add trace ID to request context
		ctx := logger.ContextWithTraceID(r.Context(), traceID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// accessLogMiddleware logs each request with structured fields.
func accessLogMiddleware(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Wrap response writer to capture status code
		rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		next.ServeHTTP(rw, r)

		duration := time.Since(start)
		traceID := logger.TraceIDFromContext(r.Context())

		log.Info("request completed",
			slog.String("trace_id", traceID),
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", rw.statusCode),
			slog.Int64("duration_ms", duration.Milliseconds()),
			slog.String("remote_addr", r.RemoteAddr),
		)
	})
}

// recoveryMiddleware recovers from panics and logs them.
func recoveryMiddleware(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				traceID := logger.TraceIDFromContext(r.Context())
				log.Error("panic recovered",
					slog.String("trace_id", traceID),
					slog.Any("error", err),
					slog.String("method", r.Method),
					slog.String("path", r.URL.Path),
				)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// responseWriter wraps http.ResponseWriter to capture status code.
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

// WriteHeader captures the status code before writing.
func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}
