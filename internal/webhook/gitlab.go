package webhook

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/paynezheng/ai-review-v2/internal/gitprovider"
)

// GitLabMergeRequestEvent represents a GitLab merge request webhook event.
type GitLabMergeRequestEvent struct {
	ObjectKind string `json:"object_kind"`
	EventType  string `json:"event_type"`
	Project    struct {
		ID                int    `json:"id"`
		Name              string `json:"name"`
		WebURL            string `json:"web_url"`
		GitHTTPURL        string `json:"git_http_url"`
		GitSSHURL         string `json:"git_ssh_url"`
		PathWithNamespace string `json:"path_with_namespace"`
	} `json:"project"`
	ObjectAttributes struct {
		IID          int    `json:"iid"`
		Title        string `json:"title"`
		Description  string `json:"description"`
		SourceBranch string `json:"source_branch"`
		TargetBranch string `json:"target_branch"`
		State        string `json:"state"`
		Action       string `json:"action"`
		LastCommit   struct {
			ID string `json:"id"`
		} `json:"last_commit"`
		URL    string `json:"url"`
		Author struct {
			Username string `json:"username"`
		} `json:"author"`
	} `json:"object_attributes"`
	User struct {
		Username string `json:"username"`
	} `json:"user"`
}

// GitLabNoteEvent represents a GitLab note (comment) webhook event.
type GitLabNoteEvent struct {
	ObjectKind string `json:"object_kind"`
	EventType  string `json:"event_type"`
	Project    struct {
		ID                int    `json:"id"`
		Name              string `json:"name"`
		WebURL            string `json:"web_url"`
		GitHTTPURL        string `json:"git_http_url"`
		PathWithNamespace string `json:"path_with_namespace"`
	} `json:"project"`
	MergeRequest struct {
		IID          int    `json:"iid"`
		Title        string `json:"title"`
		SourceBranch string `json:"source_branch"`
		TargetBranch string `json:"target_branch"`
		State        string `json:"state"`
	} `json:"merge_request"`
	ObjectAttributes struct {
		ID           int    `json:"id"`
		Note         string `json:"note"`
		NoteableType string `json:"noteable_type"`
		Author       struct {
			Username string `json:"username"`
		} `json:"author"`
	} `json:"object_attributes"`
}

// ParseGitLabEvent parses a GitLab webhook payload into a WebhookEvent.
func ParseGitLabEvent(payload []byte) (*WebhookEvent, error) {
	// First, determine the event type
	var base struct {
		ObjectKind string `json:"object_kind"`
	}
	if err := json.Unmarshal(payload, &base); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}

	switch base.ObjectKind {
	case "merge_request":
		return parseGitLabMergeRequestEvent(payload)
	case "note":
		return parseGitLabNoteEvent(payload)
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedEvent, base.ObjectKind)
	}
}

func parseGitLabMergeRequestEvent(payload []byte) (*WebhookEvent, error) {
	var event GitLabMergeRequestEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}

	if event.Project.ID == 0 {
		return nil, ErrMissingProjectInfo
	}
	if event.ObjectAttributes.IID == 0 {
		return nil, ErrMissingMRInfo
	}

	// Map GitLab action to our Action type
	action := mapGitLabAction(event.ObjectAttributes.Action)

	// Map GitLab state to MergeRequestState
	state := mapGitLabState(event.ObjectAttributes.State)

	return &WebhookEvent{
		Provider:  ProviderGitLab,
		EventType: EventTypeMergeRequest,
		Action:    action,
		Repository: gitprovider.Repository{
			Provider:  string(ProviderGitLab),
			ProjectID: strconv.Itoa(event.Project.ID),
			FullName:  event.Project.PathWithNamespace,
			CloneURL:  event.Project.GitHTTPURL,
			WebURL:    event.Project.WebURL,
		},
		MergeRequest: &gitprovider.MergeRequest{
			Provider:     string(ProviderGitLab),
			RepoFullName: event.Project.PathWithNamespace,
			MRNumber:     event.ObjectAttributes.IID,
			Title:        event.ObjectAttributes.Title,
			Description:  event.ObjectAttributes.Description,
			Author:       event.ObjectAttributes.Author.Username,
			SourceBranch: event.ObjectAttributes.SourceBranch,
			TargetBranch: event.ObjectAttributes.TargetBranch,
			HeadSHA:      event.ObjectAttributes.LastCommit.ID,
			State:        state,
			WebURL:       event.ObjectAttributes.URL,
		},
		ReceivedAt: time.Now(),
		RawPayload: payload,
	}, nil
}

func parseGitLabNoteEvent(payload []byte) (*WebhookEvent, error) {
	var event GitLabNoteEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}

	// Only handle MR notes
	if event.ObjectAttributes.NoteableType != "MergeRequest" {
		return nil, fmt.Errorf("%w: note on %s", ErrUnsupportedEvent, event.ObjectAttributes.NoteableType)
	}

	if event.Project.ID == 0 {
		return nil, ErrMissingProjectInfo
	}

	return &WebhookEvent{
		Provider:  ProviderGitLab,
		EventType: EventTypeNote,
		Action:    ActionComment,
		Repository: gitprovider.Repository{
			Provider:  string(ProviderGitLab),
			ProjectID: strconv.Itoa(event.Project.ID),
			FullName:  event.Project.PathWithNamespace,
			CloneURL:  event.Project.GitHTTPURL,
			WebURL:    event.Project.WebURL,
		},
		MergeRequest: &gitprovider.MergeRequest{
			Provider:     string(ProviderGitLab),
			RepoFullName: event.Project.PathWithNamespace,
			MRNumber:     event.MergeRequest.IID,
			Title:        event.MergeRequest.Title,
			SourceBranch: event.MergeRequest.SourceBranch,
			TargetBranch: event.MergeRequest.TargetBranch,
			State:        mapGitLabState(event.MergeRequest.State),
		},
		Comment: &gitprovider.Comment{
			Provider:     string(ProviderGitLab),
			RepoFullName: event.Project.PathWithNamespace,
			MRNumber:     event.MergeRequest.IID,
			CommentID:    strconv.Itoa(event.ObjectAttributes.ID),
			Body:         event.ObjectAttributes.Note,
			Author:       event.ObjectAttributes.Author.Username,
		},
		ReceivedAt: time.Now(),
		RawPayload: payload,
	}, nil
}

func mapGitLabAction(action string) Action {
	switch action {
	case "open":
		return ActionOpen
	case "update":
		return ActionUpdate
	case "merge":
		return ActionMerge
	case "close":
		return ActionClose
	case "reopen":
		return ActionReopen
	default:
		return ActionUpdate
	}
}

func mapGitLabState(state string) gitprovider.MergeRequestState {
	switch state {
	case "opened":
		return gitprovider.MRStateOpened
	case "merged":
		return gitprovider.MRStateMerged
	case "closed":
		return gitprovider.MRStateClosed
	default:
		return gitprovider.MRStateOpened
	}
}
