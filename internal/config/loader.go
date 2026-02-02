// Package config provides configuration types and loading for the HTTP server.
package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/env"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

const (
	// EnvPrefix is the prefix for environment variable overrides.
	EnvPrefix = "AI_REVIEW_"
	// DefaultConfigPath is the default configuration file path.
	DefaultConfigPath = "config/config.yaml"
)

// Load loads configuration from file and environment variables.
// Priority: environment variables > config file > defaults
func Load(configPath string) (*Config, error) {
	k := koanf.New(".")

	// Start with defaults
	cfg := DefaultConfig()

	// Load from file if exists
	if configPath == "" {
		configPath = DefaultConfigPath
	}
	if _, err := os.Stat(configPath); err == nil {
		if err := k.Load(file.Provider(configPath), yaml.Parser()); err != nil {
			return nil, fmt.Errorf("failed to load config file: %w", err)
		}
	}

	// Load from environment variables
	// AI_REVIEW_SERVER_PORT -> server.port
	if err := k.Load(env.Provider(EnvPrefix, ".", func(s string) string {
		return strings.Replace(
			strings.ToLower(strings.TrimPrefix(s, EnvPrefix)),
			"_",
			".",
			-1,
		)
	}), nil); err != nil {
		return nil, fmt.Errorf("failed to load env config: %w", err)
	}

	// Unmarshal into struct
	if err := k.Unmarshal("", cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	// Validate
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	return cfg, nil
}

// GitProviderConfig returns a gitprovider.Config for the specified provider.
// This is a helper to convert from the main config structure.
func (c *Config) GitProviderConfig(provider string) interface{} {
	switch provider {
	case "gitlab":
		return struct {
			Name          string
			BaseURL       string
			RepoToken     string
			APIToken      string
			WebhookSecret string
			Timeout       interface{}
		}{
			Name:          "gitlab",
			BaseURL:       c.GitLab.BaseURL,
			RepoToken:     c.GitLab.RepoToken,
			APIToken:      c.GitLab.APIToken,
			WebhookSecret: c.Webhook.GitLabSecret,
			Timeout:       c.GitLab.Timeout,
		}
	case "github":
		baseURL := c.GitHub.BaseURL
		if baseURL == "" {
			baseURL = "https://api.github.com"
		}
		return struct {
			Name          string
			BaseURL       string
			RepoToken     string
			APIToken      string
			WebhookSecret string
			Timeout       interface{}
		}{
			Name:          "github",
			BaseURL:       baseURL,
			RepoToken:     c.GitHub.RepoToken,
			APIToken:      c.GitHub.APIToken,
			WebhookSecret: c.Webhook.GitHubSecret,
			Timeout:       c.GitHub.Timeout,
		}
	default:
		return nil
	}
}

// WebhookConfig returns a webhook.Config from the main config.
func (c *Config) WebhookCfg() struct {
	GitLabSecret string
	GitHubSecret string
} {
	return struct {
		GitLabSecret string
		GitHubSecret string
	}{
		GitLabSecret: c.Webhook.GitLabSecret,
		GitHubSecret: c.Webhook.GitHubSecret,
	}
}

// GitConfig returns the git operations configuration.
func (c *Config) GitCfg() struct {
	ReposDir      string
	CloneTimeout  interface{}
	CleanupOnExit bool
} {
	return struct {
		ReposDir      string
		CloneTimeout  interface{}
		CleanupOnExit bool
	}{
		ReposDir:      c.Git.ReposDir,
		CloneTimeout:  c.Git.CloneTimeout,
		CleanupOnExit: c.Git.CleanupOnExit,
	}
}
