package webhook

import (
	"fmt"
	"io"
	"net/http"
)

// Parser parses webhook requests from different providers.
type Parser struct {
	validator *Validator
}

// NewParser creates a new webhook parser.
func NewParser(cfg Config) *Parser {
	return &Parser{
		validator: NewValidator(cfg),
	}
}

// Parse parses a webhook request and returns a normalized WebhookEvent.
func (p *Parser) Parse(r *http.Request) (*WebhookEvent, error) {
	// Read body
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to read body", ErrInvalidPayload)
	}

	// Detect provider
	provider := DetectProvider(r)
	if provider == "" {
		return nil, ErrUnknownProvider
	}

	// Validate signature based on provider
	switch provider {
	case ProviderGitLab:
		if err := p.validator.ValidateGitLab(r); err != nil {
			return nil, err
		}
		return ParseGitLabEvent(body)

	case ProviderGitHub:
		if err := p.validator.ValidateGitHub(r, body); err != nil {
			return nil, err
		}
		return ParseGitHubEvent(r, body)

	default:
		return nil, ErrUnknownProvider
	}
}

// ParseWithoutValidation parses a webhook request without signature validation.
// This is useful for testing or when validation is handled elsewhere.
func (p *Parser) ParseWithoutValidation(r *http.Request, body []byte) (*WebhookEvent, error) {
	provider := DetectProvider(r)
	if provider == "" {
		return nil, ErrUnknownProvider
	}

	switch provider {
	case ProviderGitLab:
		return ParseGitLabEvent(body)
	case ProviderGitHub:
		return ParseGitHubEvent(r, body)
	default:
		return nil, ErrUnknownProvider
	}
}
