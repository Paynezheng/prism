package webhook

import (
	"time"

	"github.com/paynezheng/ai-review-v2/internal/gitprovider"
)

// EventType represents the type of webhook event.
type EventType string

const (
	EventTypeMergeRequest EventType = "merge_request"
	EventTypePullRequest  EventType = "pull_request"
	EventTypeNote         EventType = "note"
	EventTypeIssueComment EventType = "issue_comment"
)

// Action represents the action that triggered the webhook.
type Action string

const (
	ActionOpen        Action = "open"
	ActionUpdate      Action = "update"
	ActionMerge       Action = "merge"
	ActionClose       Action = "close"
	ActionSynchronize Action = "synchronize"
	ActionComment     Action = "comment"
	ActionReopen      Action = "reopen"
)

// Provider represents the git platform.
type Provider string

const (
	ProviderGitLab Provider = "gitlab"
	ProviderGitHub Provider = "github"
)

// WebhookEvent is the normalized event after parsing provider-specific payload.
type WebhookEvent struct {
	// Provider is the git platform (gitlab or github).
	Provider Provider `json:"provider"`
	// EventType is the event type.
	EventType EventType `json:"event_type"`
	// Action is the action verb (open, update, merge, close, etc.).
	Action Action `json:"action"`
	// Repository is the repository information.
	Repository gitprovider.Repository `json:"repository"`
	// MergeRequest is the MR/PR information (for MR/PR events).
	MergeRequest *gitprovider.MergeRequest `json:"merge_request,omitempty"`
	// Comment is the comment information (for comment events).
	Comment *gitprovider.Comment `json:"comment,omitempty"`
	// ReceivedAt is the timestamp when the event was received.
	ReceivedAt time.Time `json:"received_at"`
	// RawPayload is the original webhook payload (for debugging).
	RawPayload []byte `json:"-"`
}

// IsMergeRequestEvent returns true if this is a MR/PR event.
func (e *WebhookEvent) IsMergeRequestEvent() bool {
	return e.EventType == EventTypeMergeRequest || e.EventType == EventTypePullRequest
}

// IsCommentEvent returns true if this is a comment event.
func (e *WebhookEvent) IsCommentEvent() bool {
	return e.EventType == EventTypeNote || e.EventType == EventTypeIssueComment
}

// ShouldTriggerReview returns true if this event should trigger a code review.
func (e *WebhookEvent) ShouldTriggerReview() bool {
	if !e.IsMergeRequestEvent() {
		return false
	}
	// Trigger on open or update (new commits)
	return e.Action == ActionOpen || e.Action == ActionUpdate || e.Action == ActionSynchronize
}
