package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
)

// Validator validates webhook requests.
type Validator struct {
	gitlabSecret string
	githubSecret string
}

// NewValidator creates a new webhook validator.
func NewValidator(cfg Config) *Validator {
	return &Validator{
		gitlabSecret: cfg.GitLabSecret,
		githubSecret: cfg.GitHubSecret,
	}
}

// ValidateGitLab validates a GitLab webhook request.
// GitLab uses a simple token comparison via X-Gitlab-Token header.
// If no secret is configured, validation is skipped (for testing environments).
func (v *Validator) ValidateGitLab(r *http.Request) error {
	// Skip validation if no secret configured (testing environment)
	if v.gitlabSecret == "" {
		return nil
	}

	token := r.Header.Get("X-Gitlab-Token")
	if token == "" {
		return ErrMissingSignature
	}

	// Use constant-time comparison to prevent timing attacks
	if subtle.ConstantTimeCompare([]byte(token), []byte(v.gitlabSecret)) != 1 {
		return ErrSignatureMismatch
	}

	return nil
}

// ValidateGitHub validates a GitHub webhook request.
// GitHub uses HMAC-SHA256 signature via X-Hub-Signature-256 header.
// If no secret is configured, validation is skipped (for testing environments).
func (v *Validator) ValidateGitHub(r *http.Request, body []byte) error {
	// Skip validation if no secret configured (testing environment)
	if v.githubSecret == "" {
		return nil
	}

	signature := r.Header.Get("X-Hub-Signature-256")
	if signature == "" {
		return ErrMissingSignature
	}

	// Signature format: sha256=<hex>
	if !strings.HasPrefix(signature, "sha256=") {
		return ErrInvalidSignature
	}

	expectedSig := signature[7:] // Remove "sha256=" prefix

	// Compute HMAC-SHA256
	mac := hmac.New(sha256.New, []byte(v.githubSecret))
	mac.Write(body)
	actualSig := hex.EncodeToString(mac.Sum(nil))

	// Use constant-time comparison
	if subtle.ConstantTimeCompare([]byte(expectedSig), []byte(actualSig)) != 1 {
		return ErrSignatureMismatch
	}

	return nil
}

// DetectProvider detects the provider from request headers.
func DetectProvider(r *http.Request) Provider {
	// GitLab sends X-Gitlab-Token or X-Gitlab-Event
	if r.Header.Get("X-Gitlab-Token") != "" || r.Header.Get("X-Gitlab-Event") != "" {
		return ProviderGitLab
	}

	// GitHub sends X-GitHub-Event and X-Hub-Signature-256
	if r.Header.Get("X-GitHub-Event") != "" {
		return ProviderGitHub
	}

	return ""
}
