// Package webhook provides webhook event parsing and validation.
package webhook

// Config holds configuration for webhook handling.
type Config struct {
	// GitLabSecret is the secret token for GitLab webhook validation.
	// Compared directly with X-Gitlab-Token header.
	GitLabSecret string `koanf:"gitlab_secret"`
	// GitHubSecret is the secret for GitHub webhook HMAC-SHA256 validation.
	GitHubSecret string `koanf:"github_secret"`
}

// Validate checks configuration validity.
// Note: Webhook secrets are optional for testing environments.
func (c *Config) Validate() error {
	// Secrets are optional - if not set, validation will be skipped
	return nil
}
