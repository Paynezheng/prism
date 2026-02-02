// Package traceid provides trace ID generation and handling.
package traceid

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
)

// contextKey is a private type for context keys to avoid collisions.
type contextKey struct{}

// traceIDKey is the context key for storing trace IDs.
var traceIDKey = contextKey{}

const (
	// MaxTraceIDLength is the maximum allowed length for a trace ID.
	MaxTraceIDLength = 128
)

// Generate creates a new UUID v4 trace ID.
func Generate() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	// Set version (4) and variant (RFC 4122)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// WithTraceID returns a new context with the given trace ID.
func WithTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, traceIDKey, traceID)
}

// FromContext extracts the trace ID from context, returns empty string if not found.
func FromContext(ctx context.Context) string {
	if v := ctx.Value(traceIDKey); v != nil {
		if tid, ok := v.(string); ok {
			return tid
		}
	}
	return ""
}

// LogAttr returns a slog attribute for the trace ID from context.
// Returns an empty group if no trace ID is present.
func LogAttr(ctx context.Context) slog.Attr {
	if tid := FromContext(ctx); tid != "" {
		return slog.String("trace_id", tid)
	}
	return slog.Attr{}
}

// LogArgs returns slog args with trace_id prepended if present in context.
func LogArgs(ctx context.Context, args ...any) []any {
	if tid := FromContext(ctx); tid != "" {
		return append([]any{slog.String("trace_id", tid)}, args...)
	}
	return args
}

// Validate checks if a trace ID is valid.
// Returns the trace ID if valid, empty string otherwise.
func Validate(traceID string) string {
	if len(traceID) == 0 || len(traceID) > MaxTraceIDLength {
		return ""
	}
	// Accept any printable ASCII string up to max length
	for _, r := range traceID {
		if r < 32 || r > 126 {
			return ""
		}
	}
	return traceID
}
