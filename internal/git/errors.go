package git

import "errors"

// Sentinel errors for git operations.
var (
	// Config errors
	ErrMissingReposDir = errors.New("git: missing repos directory")

	// Clone errors
	ErrCloneFailed      = errors.New("git: clone failed")
	ErrCloneTimeout     = errors.New("git: clone timeout")
	ErrAuthFailed       = errors.New("git: authentication failed")
	ErrRepositoryExists = errors.New("git: repository already exists")
	ErrInvalidCloneURL  = errors.New("git: invalid clone URL")

	// Fetch errors
	ErrFetchFailed  = errors.New("git: fetch failed")
	ErrFetchTimeout = errors.New("git: fetch timeout")

	// Diff errors
	ErrDiffFailed       = errors.New("git: diff failed")
	ErrInvalidCommitRef = errors.New("git: invalid commit reference")
	ErrCommitNotFound   = errors.New("git: commit not found")

	// Grep errors
	ErrGrepFailed      = errors.New("git: grep failed")
	ErrPatternRequired = errors.New("git: search pattern required")

	// File errors
	ErrFileNotFound = errors.New("git: file not found")
	ErrReadFailed   = errors.New("git: read failed")

	// Cleanup errors
	ErrCleanupFailed = errors.New("git: cleanup failed")

	// Command errors
	ErrCommandFailed  = errors.New("git: command failed")
	ErrCommandTimeout = errors.New("git: command timeout")
	ErrGitNotFound    = errors.New("git: git executable not found")
)
