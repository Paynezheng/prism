// Package llm provides LLM client interfaces and implementations.
package llm

import (
	"context"
	"math/rand"
	"net/http"
	"time"
)

// RetryPolicy defines retry behavior for LLM requests.
type RetryPolicy struct {
	MaxRetries int           // Maximum number of retry attempts
	BaseDelay  time.Duration // Initial delay before first retry
	MaxDelay   time.Duration // Maximum delay between retries
}

// DefaultRetryPolicy returns the default retry policy.
func DefaultRetryPolicy() *RetryPolicy {
	return &RetryPolicy{
		MaxRetries: 3,
		BaseDelay:  1 * time.Second,
		MaxDelay:   8 * time.Second,
	}
}

// IsRetryableStatus returns true if the HTTP status code is retryable.
func IsRetryableStatus(statusCode int) bool {
	switch statusCode {
	case http.StatusTooManyRequests, // 429
		http.StatusInternalServerError, // 500
		http.StatusBadGateway,          // 502
		http.StatusServiceUnavailable,  // 503
		http.StatusGatewayTimeout:      // 504
		return true
	}
	return false
}

// CalculateDelay calculates the delay for a given retry attempt using exponential backoff with jitter.
func (p *RetryPolicy) CalculateDelay(attempt int) time.Duration {
	// Exponential backoff: baseDelay * 2^attempt
	delay := p.BaseDelay * time.Duration(1<<uint(attempt))
	if delay > p.MaxDelay {
		delay = p.MaxDelay
	}
	// Add jitter (0-25% of delay)
	jitter := time.Duration(rand.Int63n(int64(delay / 4)))
	return delay + jitter
}

// RetryFunc is a function that can be retried.
type RetryFunc func(ctx context.Context) (*Response, error)

// DoWithRetry executes the function with retry logic.
func (p *RetryPolicy) DoWithRetry(ctx context.Context, fn RetryFunc) (*Response, error) {
	var lastErr error

	for attempt := 0; attempt <= p.MaxRetries; attempt++ {
		resp, err := fn(ctx)
		if err == nil {
			return resp, nil
		}

		lastErr = err

		// Check if error is retryable
		if !IsRetryable(err) {
			return nil, err
		}

		// Don't retry if we've exhausted attempts
		if attempt >= p.MaxRetries {
			break
		}

		// Calculate delay and wait
		delay := p.CalculateDelay(attempt)
		select {
		case <-ctx.Done():
			return nil, NewTimeoutError(ctx.Err())
		case <-time.After(delay):
			// Continue to next attempt
		}
	}

	return nil, lastErr
}
