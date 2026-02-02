// Package llm provides LLM client interfaces and implementations.
package llm

import "context"

// Provider defines the interface for LLM providers.
type Provider interface {
	// Name returns the provider name.
	Name() string

	// Complete sends a completion request and returns the response.
	Complete(ctx context.Context, req *Request) (*Response, error)

	// Stream sends a streaming completion request.
	// The callback is called for each chunk received.
	// Returns the final aggregated response and any error.
	Stream(ctx context.Context, req *Request, callback StreamCallback) (*Response, error)
}

// StreamCallback is called for each chunk in a streaming response.
type StreamCallback func(chunk string) error
