// Package llm provides LLM client interfaces and implementations.
package llm

import (
	"context"
	"sync"

	"github.com/paynezheng/ai-review-v2/internal/executor"
)

// Client is the main LLM client that manages providers and requests.
type Client struct {
	config    *Config
	providers map[string]Provider
	logger    *Logger
	stats     *Stats
	retry     *RetryPolicy
	mu        sync.RWMutex
}

// NewClient creates a new LLM client.
func NewClient(cfg *Config) (*Client, error) {
	if cfg == nil {
		cfg = DefaultConfig()
	}

	if len(cfg.Providers) == 0 {
		return nil, ErrNoProviders
	}

	// Create logger
	logger, err := NewLogger(cfg.LogFile)
	if err != nil {
		// Fall back to nop logger
		logger = NewNopLogger()
	}

	// Create stats tracker
	stats := NewStats(cfg.StatsFlushInterval, logger)

	// Create client
	client := &Client{
		config:    cfg,
		providers: make(map[string]Provider),
		logger:    logger,
		stats:     stats,
		retry:     DefaultRetryPolicy(),
	}

	// Register providers
	for i := range cfg.Providers {
		providerCfg := &cfg.Providers[i]
		provider := NewOpenAIProvider(providerCfg)
		client.providers[providerCfg.Name] = provider
	}

	return client, nil
}

// Start starts background tasks (stats flush).
func (c *Client) Start(ctx context.Context) {
	c.stats.StartPeriodicFlush(ctx)
}

// Close closes the client and releases resources.
func (c *Client) Close() error {
	c.stats.Stop()
	return c.logger.Close()
}

// Complete sends a synchronous completion request.
func (c *Client) Complete(ctx context.Context, req *Request) (*Response, error) {
	// Validate request
	if err := c.validateRequest(req); err != nil {
		return nil, err
	}

	// Get provider
	provider, providerCfg, err := c.getProvider(req.Provider)
	if err != nil {
		return nil, err
	}

	// Apply defaults
	req = req.WithDefaults(providerCfg)
	if req.Provider == "" {
		req.Provider = provider.Name()
	}

	// Create context with timeout
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}

	// Execute with retry
	var resp *Response
	var callErr error

	if c.retry != nil && providerCfg.MaxRetries > 0 {
		policy := &RetryPolicy{
			MaxRetries: providerCfg.MaxRetries,
			BaseDelay:  c.retry.BaseDelay,
			MaxDelay:   c.retry.MaxDelay,
		}
		resp, callErr = policy.DoWithRetry(ctx, func(ctx context.Context) (*Response, error) {
			return provider.Complete(ctx, req)
		})
	} else {
		resp, callErr = provider.Complete(ctx, req)
	}

	// Log and record stats
	c.logger.LogRequest(req, resp, callErr)
	c.stats.Record(req, resp, callErr)

	return resp, callErr
}

// Stream sends a streaming completion request.
func (c *Client) Stream(ctx context.Context, req *Request, callback StreamCallback) (*Response, error) {
	// Validate request
	if err := c.validateRequest(req); err != nil {
		return nil, err
	}

	// Get provider
	provider, providerCfg, err := c.getProvider(req.Provider)
	if err != nil {
		return nil, err
	}

	// Apply defaults
	req = req.WithDefaults(providerCfg)
	if req.Provider == "" {
		req.Provider = provider.Name()
	}

	// Create context with timeout
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}

	// Execute (no retry for streaming)
	resp, callErr := provider.Stream(ctx, req, callback)

	// Log and record stats
	c.logger.LogRequest(req, resp, callErr)
	c.stats.Record(req, resp, callErr)

	return resp, callErr
}

// GetStats returns current token usage statistics.
func (c *Client) GetStats() *StatsResponse {
	return c.stats.Get()
}

// NewAsyncCall creates an AsyncCall for use in executor workflows.
func (c *Client) NewAsyncCall(req *Request) *executor.AsyncCall {
	return &executor.AsyncCall{
		ID:      AsyncCallKey(req.ID),
		Timeout: req.Timeout,
		Handler: func(ctx context.Context) (any, error) {
			return c.Complete(ctx, req)
		},
	}
}

// AsyncCallKey returns the key used to store async call results in task.Data.
func AsyncCallKey(requestID string) string {
	return "llm_" + requestID
}

// GetAsyncResult retrieves an LLM response from task data.
func GetAsyncResult(data map[string]any, requestID string) (*Response, error) {
	key := "async_" + AsyncCallKey(requestID)
	result, ok := data[key]
	if !ok {
		return nil, nil
	}

	resp, ok := result.(*Response)
	if !ok {
		return nil, NewInvalidRequestError(0, "invalid async result type")
	}

	return resp, nil
}

// validateRequest validates the request fields.
func (c *Client) validateRequest(req *Request) error {
	if req == nil {
		return ErrEmptyMessages
	}
	if len(req.Messages) == 0 {
		return ErrEmptyMessages
	}
	return nil
}

// getProvider returns the provider by name or the default provider.
func (c *Client) getProvider(name string) (Provider, *ProviderConfig, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	// Use specified provider or default
	providerName := name
	if providerName == "" {
		providerName = c.config.DefaultProvider
	}
	if providerName == "" && len(c.config.Providers) > 0 {
		providerName = c.config.Providers[0].Name
	}

	provider, ok := c.providers[providerName]
	if !ok {
		return nil, nil, NewProviderNotFoundError(providerName)
	}

	providerCfg := c.config.GetProvider(providerName)
	return provider, providerCfg, nil
}

// SetRetryPolicy sets a custom retry policy.
func (c *Client) SetRetryPolicy(policy *RetryPolicy) {
	c.retry = policy
}
