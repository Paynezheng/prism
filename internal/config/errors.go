// Package config provides configuration types and loading for the HTTP server.
package config

import "errors"

var (
	// ErrInvalidPort indicates the port is outside valid range 1-65535.
	ErrInvalidPort = errors.New("port must be between 1 and 65535")
	// ErrInvalidTimeout indicates a timeout value is not positive.
	ErrInvalidTimeout = errors.New("timeout must be greater than 0")
	// ErrInvalidLogLevel indicates an unsupported log level.
	ErrInvalidLogLevel = errors.New("log level must be one of: debug, info, warn, error")
	// ErrInvalidLogFormat indicates an unsupported log format.
	ErrInvalidLogFormat = errors.New("log format must be one of: json, text")
	// ErrInvalidWorkerCount indicates worker count is less than 1.
	ErrInvalidWorkerCount = errors.New("worker count must be at least 1")
	// ErrInvalidQueueSize indicates queue size is less than 1.
	ErrInvalidQueueSize = errors.New("queue size must be at least 1")
)
