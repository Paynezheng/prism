package webhook

import "errors"

// Sentinel errors for webhook operations.
var (
	// Config errors
	ErrNoWebhookSecretConfigured = errors.New("webhook: no webhook secret configured")

	// Validation errors
	ErrMissingSignature  = errors.New("webhook: missing signature header")
	ErrInvalidSignature  = errors.New("webhook: invalid signature")
	ErrSignatureMismatch = errors.New("webhook: signature mismatch")

	// Parsing errors
	ErrInvalidPayload     = errors.New("webhook: invalid payload")
	ErrUnsupportedEvent   = errors.New("webhook: unsupported event type")
	ErrMissingEventType   = errors.New("webhook: missing event type")
	ErrUnknownProvider    = errors.New("webhook: unknown provider")
	ErrMissingProjectInfo = errors.New("webhook: missing project information")
	ErrMissingMRInfo      = errors.New("webhook: missing merge request information")

	// Processing errors
	ErrEventIgnored = errors.New("webhook: event ignored")
)
