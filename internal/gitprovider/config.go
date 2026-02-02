// Package gitprovider provides Git platform integration (GitLab/GitHub).
package gitprovider

import "time"

// Config holds configuration for a git provider instance.
type Config struct {
	// Name is the provider identifier (gitlab or github).
	Name string `koanf:"name"`
	// BaseURL is the API base URL.
	BaseURL string `koanf:"base_url"`
	// RepoToken is the token for clone/fetch operations (read_repository scope).
	RepoToken string `koanf:"repo_token"`
	// APIToken is the token for API operations (api scope for comments, MR info).
	APIToken string `koanf:"api_token"`
	// WebhookSecret is the secret/token to validate webhook requests.
	WebhookSecret string `koanf:"webhook_secret"`
	// InstanceID is an optional logical name for multi-instance setups.
	InstanceID string `koanf:"instance_id"`
	// Timeout for API requests.
	Timeout time.Duration `koanf:"timeout"`
}

// Validate checks that required fields are set.
// Note: WebhookSecret is optional for testing environments.
func (c *Config) Validate() error {
	if c.Name == "" {
		return ErrMissingProviderName
	}
	if c.Name != "gitlab" && c.Name != "github" {
		return ErrInvalidProviderName
	}
	if c.BaseURL == "" {
		return ErrMissingBaseURL
	}
	if c.RepoToken == "" {
		return ErrMissingRepoToken
	}
	if c.APIToken == "" {
		return ErrMissingAPIToken
	}
	// WebhookSecret is optional - validation handled separately
	return nil
}
