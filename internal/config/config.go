// Package config provides configuration types and loading for the HTTP server.
package config

import "time"

// Config is the root configuration structure.
type Config struct {
	Server   ServerConfig   `koanf:"server"`
	Log      LogConfig      `koanf:"log"`
	Executor ExecutorConfig `koanf:"executor"`
	LLM      LLMConfig      `koanf:"llm"`
	Git      GitConfig      `koanf:"git"`
	GitLab   GitLabConfig   `koanf:"gitlab"`
	GitHub   GitHubConfig   `koanf:"github"`
	Webhook  WebhookConfig  `koanf:"webhook"`
}

// ServerConfig holds HTTP server configuration.
type ServerConfig struct {
	Host            string        `koanf:"host"`             // Listen address, default 0.0.0.0
	Port            int           `koanf:"port"`             // Listen port, default 16642
	ReadTimeout     time.Duration `koanf:"read_timeout"`     // Read timeout, default 30s
	WriteTimeout    time.Duration `koanf:"write_timeout"`    // Write timeout, default 30s
	ShutdownTimeout time.Duration `koanf:"shutdown_timeout"` // Shutdown timeout, default 30s
}

// LogConfig holds logging configuration.
type LogConfig struct {
	Level  string `koanf:"level"`  // Log level: debug/info/warn/error, default info
	Format string `koanf:"format"` // Log format: json/text, default json
}

// ExecutorConfig holds task executor configuration.
type ExecutorConfig struct {
	WorkerCount int `koanf:"worker_count"` // Number of worker goroutines, default 5
	QueueSize   int `koanf:"queue_size"`   // Task queue capacity, default 100
}

// LLMConfig holds LLM client configuration.
type LLMConfig struct {
	DefaultProvider    string           `koanf:"default_provider"`     // Default provider name
	LogFile            string           `koanf:"log_file"`             // LLM usage log file path
	StatsFlushInterval time.Duration    `koanf:"stats_flush_interval"` // Stats flush interval
	Providers          []ProviderConfig `koanf:"providers"`            // Provider configurations
}

// ProviderConfig holds configuration for an LLM provider.
type ProviderConfig struct {
	Name         string        `koanf:"name"`          // Provider name (unique identifier)
	Endpoint     string        `koanf:"endpoint"`      // API endpoint URL
	APIKey       string        `koanf:"api_key"`       // API key (supports ${ENV_VAR} references)
	DefaultModel string        `koanf:"default_model"` // Default model name
	Timeout      time.Duration `koanf:"timeout"`       // Request timeout
	MaxRetries   int           `koanf:"max_retries"`   // Maximum retry attempts
}

// GitConfig holds local git operations configuration.
type GitConfig struct {
	ReposDir      string        `koanf:"repos_dir"`       // Base directory for cloned repos
	CloneTimeout  time.Duration `koanf:"clone_timeout"`   // Clone operation timeout
	CleanupOnExit bool          `koanf:"cleanup_on_exit"` // Whether to cleanup repos on exit
}

// GitLabConfig holds GitLab provider configuration.
type GitLabConfig struct {
	BaseURL   string        `koanf:"base_url"`   // GitLab instance URL
	RepoToken string        `koanf:"repo_token"` // Token for git clone operations
	APIToken  string        `koanf:"api_token"`  // Token for GitLab API operations
	Timeout   time.Duration `koanf:"timeout"`    // API request timeout
}

// GitHubConfig holds GitHub provider configuration.
type GitHubConfig struct {
	BaseURL   string        `koanf:"base_url"`   // GitHub Enterprise URL (empty for github.com)
	RepoToken string        `koanf:"repo_token"` // Token for git clone operations
	APIToken  string        `koanf:"api_token"`  // Token for GitHub API operations
	Timeout   time.Duration `koanf:"timeout"`    // API request timeout
}

// WebhookConfig holds webhook configuration.
type WebhookConfig struct {
	GitLabSecret string `koanf:"gitlab_secret"` // GitLab webhook secret token
	GitHubSecret string `koanf:"github_secret"` // GitHub webhook HMAC secret
}

// DefaultConfig returns a Config with default values.
func DefaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			Host:            "0.0.0.0",
			Port:            16642,
			ReadTimeout:     30 * time.Second,
			WriteTimeout:    30 * time.Second,
			ShutdownTimeout: 30 * time.Second,
		},
		Log: LogConfig{
			Level:  "info",
			Format: "json",
		},
		Executor: ExecutorConfig{
			WorkerCount: 5,
			QueueSize:   100,
		},
		LLM: LLMConfig{
			DefaultProvider:    "openai",
			LogFile:            "log/llm-usage.log",
			StatsFlushInterval: 5 * time.Minute,
			Providers:          nil,
		},
		Git: GitConfig{
			ReposDir:      "/tmp/ai-review-repos",
			CloneTimeout:  5 * time.Minute,
			CleanupOnExit: true,
		},
		GitLab: GitLabConfig{
			BaseURL: "https://gitlab.com",
			Timeout: 30 * time.Second,
		},
		GitHub: GitHubConfig{
			BaseURL: "",
			Timeout: 30 * time.Second,
		},
		Webhook: WebhookConfig{},
	}
}

// Validate validates the configuration.
func (c *Config) Validate() error {
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return ErrInvalidPort
	}
	if c.Server.ReadTimeout <= 0 {
		return ErrInvalidTimeout
	}
	if c.Server.WriteTimeout <= 0 {
		return ErrInvalidTimeout
	}
	if c.Server.ShutdownTimeout <= 0 {
		return ErrInvalidTimeout
	}
	switch c.Log.Level {
	case "debug", "info", "warn", "error":
		// valid
	default:
		return ErrInvalidLogLevel
	}
	switch c.Log.Format {
	case "json", "text":
		// valid
	default:
		return ErrInvalidLogFormat
	}
	if c.Executor.WorkerCount < 1 {
		return ErrInvalidWorkerCount
	}
	if c.Executor.QueueSize < 1 {
		return ErrInvalidQueueSize
	}
	return nil
}
