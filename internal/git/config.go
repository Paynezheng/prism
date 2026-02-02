// Package git provides local git operations (clone, diff, grep).
package git

import "time"

// Config holds configuration for git operations.
type Config struct {
	// ReposDir is the base directory for cloned repositories.
	ReposDir string `koanf:"repos_dir"`
	// CloneTimeout is the timeout for clone operations.
	CloneTimeout time.Duration `koanf:"clone_timeout"`
	// FetchTimeout is the timeout for fetch operations.
	FetchTimeout time.Duration `koanf:"fetch_timeout"`
	// Cleanup configuration.
	Cleanup CleanupConfig `koanf:"cleanup"`
}

// CleanupConfig holds cleanup strategy configuration.
type CleanupConfig struct {
	// Enabled indicates whether automatic cleanup is enabled.
	Enabled bool `koanf:"enabled"`
	// MaxAge is the maximum age of repositories before cleanup.
	MaxAge time.Duration `koanf:"max_age"`
}

// Validate checks that required fields are set.
func (c *Config) Validate() error {
	if c.ReposDir == "" {
		return ErrMissingReposDir
	}
	if c.CloneTimeout <= 0 {
		c.CloneTimeout = 5 * time.Minute // default
	}
	if c.FetchTimeout <= 0 {
		c.FetchTimeout = 30 * time.Second // default
	}
	return nil
}
