// Package llm provides LLM client interfaces and implementations.
package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// OpenAIProvider implements the Provider interface for OpenAI-compatible APIs.
type OpenAIProvider struct {
	config     *ProviderConfig
	httpClient *http.Client
}

// NewOpenAIProvider creates a new OpenAI provider.
func NewOpenAIProvider(cfg *ProviderConfig) *OpenAIProvider {
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 60 * time.Second
	}

	return &OpenAIProvider{
		config: cfg,
		httpClient: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

// Name returns the provider name.
func (p *OpenAIProvider) Name() string {
	return p.config.Name
}

// Complete sends a completion request to the OpenAI API.
func (p *OpenAIProvider) Complete(ctx context.Context, req *Request) (*Response, error) {
	start := time.Now()

	// Build OpenAI request
	openaiReq := p.buildRequest(req, false)

	// Send request
	respBody, statusCode, err := p.doRequest(ctx, openaiReq)
	if err != nil {
		return nil, err
	}

	// Parse response
	resp, err := p.parseResponse(respBody, statusCode)
	if err != nil {
		return nil, err
	}

	resp.DurationMs = time.Since(start).Milliseconds()
	return resp, nil
}

// Stream sends a streaming completion request.
func (p *OpenAIProvider) Stream(ctx context.Context, req *Request, callback StreamCallback) (*Response, error) {
	start := time.Now()

	// Build OpenAI request with streaming
	openaiReq := p.buildRequest(req, true)

	// Create HTTP request
	jsonData, err := json.Marshal(openaiReq)
	if err != nil {
		return nil, NewInvalidRequestError(0, "failed to marshal request")
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint(), bytes.NewReader(jsonData))
	if err != nil {
		return nil, NewInvalidRequestError(0, "failed to create request")
	}

	p.setHeaders(httpReq)

	// Send request
	httpResp, err := p.httpClient.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, NewTimeoutError(ctx.Err())
		}
		return nil, NewServerError(0, "request failed", err)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(httpResp.Body)
		return nil, p.mapError(httpResp.StatusCode, body)
	}

	// Process streaming response
	resp, err := p.processStream(httpResp.Body, callback)
	if err != nil {
		return nil, err
	}

	resp.DurationMs = time.Since(start).Milliseconds()
	return resp, nil
}

// OpenAI API structures

type openaiRequest struct {
	Model         string          `json:"model"`
	Messages      []openaiMessage `json:"messages"`
	Temperature   float64         `json:"temperature,omitempty"`
	MaxTokens     int             `json:"max_tokens,omitempty"`
	Stream        bool            `json:"stream,omitempty"`
	StreamOptions *streamOptions  `json:"stream_options,omitempty"`
}

type openaiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type openaiResponse struct {
	ID      string         `json:"id"`
	Object  string         `json:"object"`
	Created int64          `json:"created"`
	Model   string         `json:"model"`
	Choices []openaiChoice `json:"choices"`
	Usage   *openaiUsage   `json:"usage,omitempty"`
	Error   *openaiError   `json:"error,omitempty"`
}

type openaiChoice struct {
	Index        int            `json:"index"`
	Message      *openaiMessage `json:"message,omitempty"`
	Delta        *openaiMessage `json:"delta,omitempty"`
	FinishReason string         `json:"finish_reason,omitempty"`
}

type openaiUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type openaiError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    string `json:"code"`
}

func (p *OpenAIProvider) buildRequest(req *Request, stream bool) *openaiRequest {
	messages := make([]openaiMessage, len(req.Messages))
	for i, m := range req.Messages {
		messages[i] = openaiMessage{Role: m.Role, Content: m.Content}
	}

	openaiReq := &openaiRequest{
		Model:       req.Model,
		Messages:    messages,
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
		Stream:      stream,
	}

	if stream {
		openaiReq.StreamOptions = &streamOptions{IncludeUsage: true}
	}

	return openaiReq
}

func (p *OpenAIProvider) endpoint() string {
	endpoint := strings.TrimSuffix(p.config.Endpoint, "/")
	return endpoint + "/chat/completions"
}

func (p *OpenAIProvider) apiKey() string {
	key := p.config.APIKey
	// Expand environment variables like ${LLM_API_KEY}
	if strings.HasPrefix(key, "${") && strings.HasSuffix(key, "}") {
		envVar := key[2 : len(key)-1]
		return os.Getenv(envVar)
	}
	return key
}

func (p *OpenAIProvider) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.apiKey())
}

func (p *OpenAIProvider) doRequest(ctx context.Context, openaiReq *openaiRequest) ([]byte, int, error) {
	jsonData, err := json.Marshal(openaiReq)
	if err != nil {
		return nil, 0, NewInvalidRequestError(0, "failed to marshal request")
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint(), bytes.NewReader(jsonData))
	if err != nil {
		return nil, 0, NewInvalidRequestError(0, "failed to create request")
	}

	p.setHeaders(httpReq)

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, NewTimeoutError(ctx.Err())
		}
		return nil, 0, NewServerError(0, "request failed", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, NewServerError(resp.StatusCode, "failed to read response", err)
	}

	return body, resp.StatusCode, nil
}

func (p *OpenAIProvider) parseResponse(body []byte, statusCode int) (*Response, error) {
	if statusCode != http.StatusOK {
		return nil, p.mapError(statusCode, body)
	}

	var openaiResp openaiResponse
	if err := json.Unmarshal(body, &openaiResp); err != nil {
		return nil, NewServerError(statusCode, "failed to parse response", err)
	}

	if openaiResp.Error != nil {
		return nil, NewServerError(statusCode, openaiResp.Error.Message, nil)
	}

	if len(openaiResp.Choices) == 0 {
		return nil, NewServerError(statusCode, "no choices in response", nil)
	}

	content := ""
	finishReason := ""
	if openaiResp.Choices[0].Message != nil {
		content = openaiResp.Choices[0].Message.Content
	}
	finishReason = openaiResp.Choices[0].FinishReason

	usage := TokenUsage{}
	if openaiResp.Usage != nil {
		usage = TokenUsage{
			PromptTokens:     openaiResp.Usage.PromptTokens,
			CompletionTokens: openaiResp.Usage.CompletionTokens,
			TotalTokens:      openaiResp.Usage.TotalTokens,
		}
	}

	return &Response{
		ID:           openaiResp.ID,
		Model:        openaiResp.Model,
		Content:      content,
		FinishReason: finishReason,
		Usage:        usage,
	}, nil
}

func (p *OpenAIProvider) mapError(statusCode int, body []byte) error {
	// Try to parse error message from body
	var errResp openaiResponse
	message := "unknown error"
	if err := json.Unmarshal(body, &errResp); err == nil && errResp.Error != nil {
		message = errResp.Error.Message
	}

	switch statusCode {
	case http.StatusUnauthorized:
		return NewAuthError(statusCode, "invalid API key")
	case http.StatusForbidden:
		return NewAuthError(statusCode, message)
	case http.StatusTooManyRequests:
		return NewRateLimitError(statusCode, fmt.Errorf("%s", message))
	case http.StatusBadRequest:
		return NewInvalidRequestError(statusCode, message)
	case http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return NewServerError(statusCode, message, nil)
	default:
		return NewServerError(statusCode, message, nil)
	}
}

func (p *OpenAIProvider) processStream(body io.Reader, callback StreamCallback) (*Response, error) {
	scanner := bufio.NewScanner(body)

	var content strings.Builder
	var usage TokenUsage
	var finishReason string
	var responseID, model string

	for scanner.Scan() {
		line := scanner.Text()

		// Skip empty lines
		if line == "" {
			continue
		}

		// Skip non-data lines
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")

		// Check for stream end
		if data == "[DONE]" {
			break
		}

		var chunk openaiResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}

		if responseID == "" {
			responseID = chunk.ID
			model = chunk.Model
		}

		// Process chunk content
		if len(chunk.Choices) > 0 && chunk.Choices[0].Delta != nil {
			deltaContent := chunk.Choices[0].Delta.Content
			if deltaContent != "" {
				content.WriteString(deltaContent)
				if callback != nil {
					if err := callback(deltaContent); err != nil {
						return nil, err
					}
				}
			}
			if chunk.Choices[0].FinishReason != "" {
				finishReason = chunk.Choices[0].FinishReason
			}
		}

		// Get usage from final chunk (with stream_options.include_usage)
		if chunk.Usage != nil {
			usage = TokenUsage{
				PromptTokens:     chunk.Usage.PromptTokens,
				CompletionTokens: chunk.Usage.CompletionTokens,
				TotalTokens:      chunk.Usage.TotalTokens,
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return &Response{
			ID:           responseID,
			Model:        model,
			Content:      content.String(),
			FinishReason: finishReason,
			Usage:        usage,
		}, NewServerError(0, "stream read error", err)
	}

	return &Response{
		ID:           responseID,
		Model:        model,
		Content:      content.String(),
		FinishReason: finishReason,
		Usage:        usage,
	}, nil
}
