// Package llm provides LLM client interfaces and implementations.
package llm

import "time"

// Config holds LLM client configuration.
type Config struct {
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

// DefaultConfig returns a Config with sensible defaults.
func DefaultConfig() *Config {
	return &Config{
		DefaultProvider:    "openai",
		LogFile:            "log/llm-usage.log",
		StatsFlushInterval: 5 * time.Minute,
		Providers:          nil,
	}
}

// GetProvider returns the provider config by name, or nil if not found.
func (c *Config) GetProvider(name string) *ProviderConfig {
	for i := range c.Providers {
		if c.Providers[i].Name == name {
			return &c.Providers[i]
		}
	}
	return nil
}

// GetDefaultProvider returns the default provider config.
func (c *Config) GetDefaultProvider() *ProviderConfig {
	if c.DefaultProvider == "" && len(c.Providers) > 0 {
		return &c.Providers[0]
	}
	return c.GetProvider(c.DefaultProvider)
}
