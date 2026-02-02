package gitprovider

import "errors"

// Sentinel errors for git provider operations.
var (
	// Config errors
	ErrMissingProviderName  = errors.New("gitprovider: missing provider name")
	ErrInvalidProviderName  = errors.New("gitprovider: invalid provider name (must be gitlab or github)")
	ErrMissingBaseURL       = errors.New("gitprovider: missing base URL")
	ErrMissingRepoToken     = errors.New("gitprovider: missing repo token")
	ErrMissingAPIToken      = errors.New("gitprovider: missing API token")
	ErrMissingWebhookSecret = errors.New("gitprovider: missing webhook secret")

	// Provider errors
	ErrProviderNotFound     = errors.New("gitprovider: provider not found")
	ErrProviderNotSupported = errors.New("gitprovider: provider not supported")

	// Repository errors
	ErrRepositoryNotFound = errors.New("gitprovider: repository not found")
	ErrCloneURLRequired   = errors.New("gitprovider: clone URL is required")

	// MergeRequest errors
	ErrMergeRequestNotFound = errors.New("gitprovider: merge request not found")
	ErrInvalidMRNumber      = errors.New("gitprovider: invalid merge request number")

	// Comment errors
	ErrCommentNotFound   = errors.New("gitprovider: comment not found")
	ErrCommentBodyEmpty  = errors.New("gitprovider: comment body cannot be empty")
	ErrPermissionDenied  = errors.New("gitprovider: permission denied")
	ErrRateLimitExceeded = errors.New("gitprovider: rate limit exceeded")

	// Authentication errors
	ErrAuthenticationFailed = errors.New("gitprovider: authentication failed")
	ErrTokenExpired         = errors.New("gitprovider: token expired")

	// API errors
	ErrNotFound     = errors.New("gitprovider: resource not found")
	ErrUnauthorized = errors.New("gitprovider: unauthorized")
	ErrForbidden    = errors.New("gitprovider: forbidden")
	ErrRateLimited  = errors.New("gitprovider: rate limited")
)
