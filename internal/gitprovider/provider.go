package gitprovider

import "context"

// Provider defines the interface for git platform operations.
type Provider interface {
	// Name returns the provider name (gitlab or github).
	Name() string

	// GetMergeRequest retrieves merge request details.
	GetMergeRequest(ctx context.Context, repoFullName string, mrNumber int) (*MergeRequest, error)

	// GetMergeRequestChanges retrieves the list of changed files in a merge request.
	GetMergeRequestChanges(ctx context.Context, repoFullName string, mrNumber int) ([]string, error)

	// CreateComment creates a new comment on a merge request.
	CreateComment(ctx context.Context, req CreateCommentRequest) (*Comment, error)

	// UpdateComment updates an existing comment.
	UpdateComment(ctx context.Context, req UpdateCommentRequest) (*Comment, error)

	// DeleteComment deletes a comment.
	DeleteComment(ctx context.Context, req DeleteCommentRequest) error

	// GetRepository retrieves repository information.
	GetRepository(ctx context.Context, repoFullName string) (*Repository, error)

	// Close releases any resources held by the provider.
	Close() error
}

// ProviderFactory is a function that creates a provider instance.
type ProviderFactory func(cfg Config) (Provider, error)

// registry holds registered provider factories.
var registry = make(map[string]ProviderFactory)

// RegisterProvider registers a provider factory.
func RegisterProvider(name string, factory ProviderFactory) {
	registry[name] = factory
}

// NewProvider creates a new provider instance based on the config.
func NewProvider(cfg Config) (Provider, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	factory, ok := registry[cfg.Name]
	if !ok {
		return nil, ErrProviderNotSupported
	}

	return factory(cfg)
}

// GetRegisteredProviders returns the list of registered provider names.
func GetRegisteredProviders() []string {
	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}
	return names
}
