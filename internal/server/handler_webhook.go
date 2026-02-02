package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/paynezheng/ai-review-v2/internal/webhook"
)

// WebhookHandler handles incoming webhook requests.
type WebhookHandler struct {
	parser *webhook.Parser
	logger *slog.Logger
}

// NewWebhookHandler creates a new webhook handler.
func NewWebhookHandler(cfg webhook.Config, logger *slog.Logger) *WebhookHandler {
	return &WebhookHandler{
		parser: webhook.NewParser(cfg),
		logger: logger,
	}
}

// ServeHTTP handles webhook requests.
func (h *WebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.respondError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	// Parse webhook event
	event, err := h.parser.Parse(r)
	if err != nil {
		h.handleParseError(w, err)
		return
	}

	// Log the event
	h.logEvent(event)

	// Check if event should trigger review
	if event.ShouldTriggerReview() {
		h.logger.Info("webhook event should trigger review",
			slog.String("provider", string(event.Provider)),
			slog.String("action", string(event.Action)),
			slog.String("repo", event.Repository.FullName),
			slog.Int("mr_number", event.MergeRequest.MRNumber),
		)
		// TODO: Submit to executor queue
	}

	h.respondJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"message": "event processed",
	})
}

func (h *WebhookHandler) handleParseError(w http.ResponseWriter, err error) {
	h.logger.Warn("webhook parse error", slog.String("error", err.Error()))

	switch {
	case errors.Is(err, webhook.ErrMissingSignature),
		errors.Is(err, webhook.ErrSignatureMismatch),
		errors.Is(err, webhook.ErrInvalidSignature):
		h.respondError(w, http.StatusUnauthorized, "invalid signature")

	case errors.Is(err, webhook.ErrInvalidPayload),
		errors.Is(err, webhook.ErrMissingProjectInfo),
		errors.Is(err, webhook.ErrMissingMRInfo):
		h.respondError(w, http.StatusBadRequest, "invalid payload")

	case errors.Is(err, webhook.ErrUnsupportedEvent):
		// Still return 200 for unsupported events (don't retry)
		h.respondJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"message": "event ignored",
		})

	case errors.Is(err, webhook.ErrUnknownProvider):
		h.respondError(w, http.StatusBadRequest, "unknown provider")

	default:
		h.respondError(w, http.StatusInternalServerError, "internal error")
	}
}

func (h *WebhookHandler) logEvent(event *webhook.WebhookEvent) {
	logAttrs := []any{
		slog.String("provider", string(event.Provider)),
		slog.String("event_type", string(event.EventType)),
		slog.String("action", string(event.Action)),
		slog.String("repo", event.Repository.FullName),
	}

	if event.MergeRequest != nil {
		logAttrs = append(logAttrs,
			slog.Int("mr_number", event.MergeRequest.MRNumber),
			slog.String("mr_title", event.MergeRequest.Title),
			slog.String("source_branch", event.MergeRequest.SourceBranch),
			slog.String("target_branch", event.MergeRequest.TargetBranch),
		)
	}

	if event.Comment != nil {
		logAttrs = append(logAttrs,
			slog.String("comment_id", event.Comment.CommentID),
			slog.String("comment_author", event.Comment.Author),
		)
	}

	h.logger.Info("webhook event received", logAttrs...)
}

func (h *WebhookHandler) respondJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (h *WebhookHandler) respondError(w http.ResponseWriter, status int, message string) {
	h.respondJSON(w, status, map[string]string{"error": message})
}
