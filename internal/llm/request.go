// Package llm provides LLM client interfaces and implementations.
package llm

import "time"

// Request represents an LLM completion request.
type Request struct {
	ID          string        // Request unique identifier (for logging/tracing)
	Provider    string        // Provider name (empty uses default)
	Model       string        // Model name (e.g., gpt-4o)
	Messages    []Message     // Conversation messages
	Temperature float64       // Generation temperature (0-2, default 0.7)
	MaxTokens   int           // Maximum output tokens
	TaskID      string        // Associated task ID (for logging)
	TaskType    string        // Task type (for stats grouping)
	Timeout     time.Duration // Request timeout (overrides provider default)
}

// Message represents a conversation message.
type Message struct {
	Role    string // Role: system, user, or assistant
	Content string // Message content
}

// WithDefaults returns a copy of the request with defaults applied.
func (r *Request) WithDefaults(providerCfg *ProviderConfig) *Request {
	req := *r
	if req.Model == "" && providerCfg != nil {
		req.Model = providerCfg.DefaultModel
	}
	if req.Temperature == 0 {
		req.Temperature = 0.7
	}
	if req.Timeout == 0 && providerCfg != nil {
		req.Timeout = providerCfg.Timeout
	}
	if req.Timeout == 0 {
		req.Timeout = 60 * time.Second
	}
	return &req
}

// PromptSummary returns the first 100 characters of the last user message.
func (r *Request) PromptSummary() string {
	for i := len(r.Messages) - 1; i >= 0; i-- {
		if r.Messages[i].Role == "user" {
			content := r.Messages[i].Content
			if len(content) > 100 {
				return content[:100]
			}
			return content
		}
	}
	return ""
}
