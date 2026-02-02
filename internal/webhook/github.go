package webhook

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/paynezheng/ai-review-v2/internal/gitprovider"
)

// GitHubPullRequestEvent represents a GitHub pull request webhook event.
type GitHubPullRequestEvent struct {
	Action      string            `json:"action"`
	Number      int               `json:"number"`
	PullRequest GitHubPullRequest `json:"pull_request"`
	Repository  GitHubRepository  `json:"repository"`
	Sender      GitHubUser        `json:"sender"`
}

// GitHubPullRequest represents a GitHub PR in a webhook payload.
type GitHubPullRequest struct {
	ID        int64      `json:"id"`
	Number    int        `json:"number"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	State     string     `json:"state"`
	Draft     bool       `json:"draft"`
	User      GitHubUser `json:"user"`
	Head      GitHubRef  `json:"head"`
	Base      GitHubRef  `json:"base"`
	HTMLURL   string     `json:"html_url"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// GitHubRef represents a git reference (branch) in GitHub.
type GitHubRef struct {
	Ref  string            `json:"ref"`
	SHA  string            `json:"sha"`
	Repo *GitHubRepository `json:"repo,omitempty"`
}

// GitHubRepository represents a GitHub repository.
type GitHubRepository struct {
	ID       int64      `json:"id"`
	Name     string     `json:"name"`
	FullName string     `json:"full_name"`
	Private  bool       `json:"private"`
	HTMLURL  string     `json:"html_url"`
	CloneURL string     `json:"clone_url"`
	Owner    GitHubUser `json:"owner"`
}

// GitHubUser represents a GitHub user.
type GitHubUser struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

// GitHubIssueCommentEvent represents a GitHub issue/PR comment webhook event.
type GitHubIssueCommentEvent struct {
	Action     string           `json:"action"`
	Issue      GitHubIssue      `json:"issue"`
	Comment    GitHubComment    `json:"comment"`
	Repository GitHubRepository `json:"repository"`
	Sender     GitHubUser       `json:"sender"`
}

// GitHubIssue represents a GitHub issue (also used for PR comment events).
type GitHubIssue struct {
	Number      int            `json:"number"`
	Title       string         `json:"title"`
	State       string         `json:"state"`
	PullRequest *GitHubIssuePR `json:"pull_request,omitempty"`
}

// GitHubIssuePR indicates that an issue is actually a PR.
type GitHubIssuePR struct {
	URL string `json:"url"`
}

// GitHubComment represents a GitHub comment.
type GitHubComment struct {
	ID        int64      `json:"id"`
	Body      string     `json:"body"`
	User      GitHubUser `json:"user"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// ParseGitHubEvent parses a GitHub webhook payload into a WebhookEvent.
func ParseGitHubEvent(r *http.Request, payload []byte) (*WebhookEvent, error) {
	eventType := r.Header.Get("X-GitHub-Event")
	if eventType == "" {
		return nil, ErrMissingEventType
	}

	switch eventType {
	case "pull_request":
		return parseGitHubPullRequestEvent(payload)
	case "issue_comment":
		return parseGitHubIssueCommentEvent(payload)
	case "ping":
		// GitHub sends a ping event when a webhook is first set up
		return &WebhookEvent{
			Provider:   ProviderGitHub,
			EventType:  EventTypePullRequest,
			Action:     ActionUpdate,
			ReceivedAt: time.Now(),
			RawPayload: payload,
		}, nil
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedEvent, eventType)
	}
}

func parseGitHubPullRequestEvent(payload []byte) (*WebhookEvent, error) {
	var event GitHubPullRequestEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}

	if event.Repository.ID == 0 {
		return nil, ErrMissingProjectInfo
	}
	if event.Number == 0 {
		return nil, ErrMissingMRInfo
	}

	action := mapGitHubPRAction(event.Action)
	state := mapGitHubPRState(event.PullRequest.State)

	return &WebhookEvent{
		Provider:  ProviderGitHub,
		EventType: EventTypePullRequest,
		Action:    action,
		Repository: gitprovider.Repository{
			Provider:  string(ProviderGitHub),
			ProjectID: strconv.FormatInt(event.Repository.ID, 10),
			FullName:  event.Repository.FullName,
			CloneURL:  event.Repository.CloneURL,
			WebURL:    event.Repository.HTMLURL,
		},
		MergeRequest: &gitprovider.MergeRequest{
			Provider:     string(ProviderGitHub),
			RepoFullName: event.Repository.FullName,
			MRNumber:     event.Number,
			Title:        event.PullRequest.Title,
			Description:  event.PullRequest.Body,
			Author:       event.PullRequest.User.Login,
			SourceBranch: event.PullRequest.Head.Ref,
			TargetBranch: event.PullRequest.Base.Ref,
			HeadSHA:      event.PullRequest.Head.SHA,
			State:        state,
			WebURL:       event.PullRequest.HTMLURL,
		},
		ReceivedAt: time.Now(),
		RawPayload: payload,
	}, nil
}

func parseGitHubIssueCommentEvent(payload []byte) (*WebhookEvent, error) {
	var event GitHubIssueCommentEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}

	// Only process comments on PRs, not regular issues
	if event.Issue.PullRequest == nil {
		return nil, fmt.Errorf("%w: comment on issue not PR", ErrUnsupportedEvent)
	}

	if event.Repository.ID == 0 {
		return nil, ErrMissingProjectInfo
	}

	action := mapGitHubCommentAction(event.Action)

	return &WebhookEvent{
		Provider:  ProviderGitHub,
		EventType: EventTypeIssueComment,
		Action:    action,
		Repository: gitprovider.Repository{
			Provider:  string(ProviderGitHub),
			ProjectID: strconv.FormatInt(event.Repository.ID, 10),
			FullName:  event.Repository.FullName,
			CloneURL:  event.Repository.CloneURL,
			WebURL:    event.Repository.HTMLURL,
		},
		MergeRequest: &gitprovider.MergeRequest{
			Provider:     string(ProviderGitHub),
			RepoFullName: event.Repository.FullName,
			MRNumber:     event.Issue.Number,
			Title:        event.Issue.Title,
			State:        mapGitHubPRState(event.Issue.State),
		},
		Comment: &gitprovider.Comment{
			Provider:     string(ProviderGitHub),
			RepoFullName: event.Repository.FullName,
			MRNumber:     event.Issue.Number,
			CommentID:    strconv.FormatInt(event.Comment.ID, 10),
			Body:         event.Comment.Body,
			Author:       event.Comment.User.Login,
			CreatedAt:    event.Comment.CreatedAt,
		},
		ReceivedAt: time.Now(),
		RawPayload: payload,
	}, nil
}

// mapGitHubPRAction maps GitHub PR actions to our Action type.
func mapGitHubPRAction(action string) Action {
	switch action {
	case "opened":
		return ActionOpen
	case "reopened":
		return ActionReopen
	case "synchronize":
		return ActionSynchronize
	case "closed":
		return ActionClose
	case "edited":
		return ActionUpdate
	case "ready_for_review":
		return ActionUpdate
	default:
		return ActionUpdate
	}
}

// mapGitHubPRState maps GitHub PR state to our MergeRequestState.
func mapGitHubPRState(state string) gitprovider.MergeRequestState {
	switch state {
	case "open":
		return gitprovider.MRStateOpened
	case "closed":
		return gitprovider.MRStateClosed
	default:
		return gitprovider.MRStateOpened
	}
}

// mapGitHubCommentAction maps GitHub comment actions.
func mapGitHubCommentAction(action string) Action {
	switch action {
	case "created":
		return ActionComment
	case "edited":
		return ActionUpdate
	case "deleted":
		return ActionClose
	default:
		return ActionComment
	}
}
