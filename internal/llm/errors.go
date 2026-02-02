// Package llm provides LLM client interfaces and implementations.
package llm

import (
	"errors"
	"fmt"
)

// Error types for LLM operations.
const (
	ErrTypeTimeout          = "timeout"
	ErrTypeRateLimit        = "rate_limit"
	ErrTypeAuth             = "auth"
	ErrTypeInvalidRequest   = "invalid_request"
	ErrTypeServerError      = "server_error"
	ErrTypeProviderNotFound = "provider_not_found"
)

// Sentinel errors.
var (
	ErrNoProviders      = errors.New("no LLM providers configured")
	ErrProviderNotFound = errors.New("LLM provider not found")
	ErrEmptyModel       = errors.New("model name is required")
	ErrEmptyMessages    = errors.New("messages are required")
	ErrInvalidAPIKey    = errors.New("invalid API key")
)

// Error represents a structured LLM error.
type Error struct {
	Type       string // Error type: timeout, rate_limit, auth, invalid_request, server_error
	Message    string // Error message
	Retryable  bool   // Whether the error is retryable
	StatusCode int    // HTTP status code (if applicable)
	Cause      error  // Underlying error
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("llm %s: %s: %v", e.Type, e.Message, e.Cause)
	}
	return fmt.Sprintf("llm %s: %s", e.Type, e.Message)
}

// Unwrap returns the underlying error.
func (e *Error) Unwrap() error {
	return e.Cause
}

// NewTimeoutError creates a timeout error.
func NewTimeoutError(cause error) *Error {
	return &Error{
		Type:      ErrTypeTimeout,
		Message:   "request timed out",
		Retryable: true,
		Cause:     cause,
	}
}

// NewRateLimitError creates a rate limit error.
func NewRateLimitError(statusCode int, cause error) *Error {
	return &Error{
		Type:       ErrTypeRateLimit,
		Message:    "rate limit exceeded",
		Retryable:  true,
		StatusCode: statusCode,
		Cause:      cause,
	}
}

// NewAuthError creates an authentication error.
func NewAuthError(statusCode int, message string) *Error {
	return &Error{
		Type:       ErrTypeAuth,
		Message:    message,
		Retryable:  false,
		StatusCode: statusCode,
	}
}

// NewInvalidRequestError creates an invalid request error.
func NewInvalidRequestError(statusCode int, message string) *Error {
	return &Error{
		Type:       ErrTypeInvalidRequest,
		Message:    message,
		Retryable:  false,
		StatusCode: statusCode,
	}
}

// NewServerError creates a server error.
func NewServerError(statusCode int, message string, cause error) *Error {
	return &Error{
		Type:       ErrTypeServerError,
		Message:    message,
		Retryable:  true,
		StatusCode: statusCode,
		Cause:      cause,
	}
}

// NewProviderNotFoundError creates a provider not found error.
func NewProviderNotFoundError(providerName string) *Error {
	return &Error{
		Type:      ErrTypeProviderNotFound,
		Message:   fmt.Sprintf("provider %q not found", providerName),
		Retryable: false,
	}
}

// IsRetryable returns true if the error is retryable.
func IsRetryable(err error) bool {
	var llmErr *Error
	if errors.As(err, &llmErr) {
		return llmErr.Retryable
	}
	return false
}
