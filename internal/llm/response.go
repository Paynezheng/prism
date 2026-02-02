// Package llm provides LLM client interfaces and implementations.
package llm

// Response represents an LLM completion response.
type Response struct {
	ID           string     // Response ID (from API)
	Model        string     // Actual model used
	Content      string     // Generated text content
	FinishReason string     // stop, length, or content_filter
	Usage        TokenUsage // Token usage statistics
	DurationMs   int64      // Request duration in milliseconds
}

// TokenUsage represents token usage statistics.
type TokenUsage struct {
	PromptTokens     int // Input token count
	CompletionTokens int // Output token count
	TotalTokens      int // Total token count
}
