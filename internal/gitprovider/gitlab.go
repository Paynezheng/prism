package gitprovider

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/paynezheng/ai-review-v2/internal/pkg/traceid"
	"github.com/xanzy/go-gitlab"
)

// GitLabProvider implements Provider for GitLab.
type GitLabProvider struct {
	client *gitlab.Client
	config Config
	logger *slog.Logger
}

// NewGitLabProvider creates a new GitLab provider.
func NewGitLabProvider(cfg Config, logger *slog.Logger) (*GitLabProvider, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	// Use API token for GitLab API operations
	client, err := gitlab.NewClient(cfg.APIToken,
		gitlab.WithBaseURL(cfg.BaseURL),
		gitlab.WithHTTPClient(&http.Client{
			Timeout: cfg.Timeout,
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("create gitlab client: %w", err)
	}

	return &GitLabProvider{
		client: client,
		config: cfg,
		logger: logger,
	}, nil
}

// Name returns the provider name.
func (p *GitLabProvider) Name() string {
	return "gitlab"
}

// GetRepository retrieves repository information.
func (p *GitLabProvider) GetRepository(ctx context.Context, repoFullName string) (*Repository, error) {
	p.logger.Info("getting repository", traceid.LogArgs(ctx,
		slog.String("project", repoFullName),
	)...)

	project, resp, err := p.client.Projects.GetProject(repoFullName, nil)
	if err != nil {
		return nil, p.handleError(err, resp, "get repository")
	}

	return &Repository{
		Provider:      "gitlab",
		ProjectID:     strconv.Itoa(project.ID),
		FullName:      project.PathWithNamespace,
		CloneURL:      project.HTTPURLToRepo,
		DefaultBranch: project.DefaultBranch,
		WebURL:        project.WebURL,
	}, nil
}

// GetMergeRequest retrieves a merge request.
func (p *GitLabProvider) GetMergeRequest(ctx context.Context, repoFullName string, mrNumber int) (*MergeRequest, error) {
	p.logger.Info("getting merge request", traceid.LogArgs(ctx,
		slog.String("project", repoFullName),
		slog.Int("mr_number", mrNumber),
	)...)

	mr, resp, err := p.client.MergeRequests.GetMergeRequest(repoFullName, mrNumber, nil)
	if err != nil {
		return nil, p.handleError(err, resp, "get merge request")
	}

	return p.toMergeRequest(mr, repoFullName), nil
}

// CreateComment creates a comment on a merge request.
func (p *GitLabProvider) CreateComment(ctx context.Context, req CreateCommentRequest) (*Comment, error) {
	p.logger.Info("creating comment", traceid.LogArgs(ctx,
		slog.String("project", req.RepoFullName),
		slog.Int("mr_number", req.MRNumber),
	)...)

	opt := &gitlab.CreateMergeRequestNoteOptions{
		Body: gitlab.Ptr(req.Body),
	}

	note, resp, err := p.client.Notes.CreateMergeRequestNote(req.RepoFullName, req.MRNumber, opt)
	if err != nil {
		return nil, p.handleError(err, resp, "create comment")
	}

	p.logger.Info("comment created", traceid.LogArgs(ctx,
		slog.String("project", req.RepoFullName),
		slog.Int("mr_number", req.MRNumber),
		slog.Int("note_id", note.ID),
	)...)

	return p.toComment(note, req.RepoFullName, req.MRNumber), nil
}

// UpdateComment updates an existing comment.
func (p *GitLabProvider) UpdateComment(ctx context.Context, req UpdateCommentRequest) (*Comment, error) {
	p.logger.Info("updating comment", traceid.LogArgs(ctx,
		slog.String("project", req.RepoFullName),
		slog.Int("mr_number", req.MRNumber),
		slog.String("comment_id", req.CommentID),
	)...)

	noteID, err := strconv.Atoi(req.CommentID)
	if err != nil {
		return nil, fmt.Errorf("invalid comment ID: %w", err)
	}

	opt := &gitlab.UpdateMergeRequestNoteOptions{
		Body: gitlab.Ptr(req.Body),
	}

	note, resp, err := p.client.Notes.UpdateMergeRequestNote(req.RepoFullName, req.MRNumber, noteID, opt)
	if err != nil {
		return nil, p.handleError(err, resp, "update comment")
	}

	p.logger.Info("comment updated", traceid.LogArgs(ctx,
		slog.String("project", req.RepoFullName),
		slog.Int("mr_number", req.MRNumber),
		slog.Int("note_id", noteID),
	)...)

	return p.toComment(note, req.RepoFullName, req.MRNumber), nil
}

// DeleteComment deletes a comment.
func (p *GitLabProvider) DeleteComment(ctx context.Context, req DeleteCommentRequest) error {
	p.logger.Info("deleting comment", traceid.LogArgs(ctx,
		slog.String("project", req.RepoFullName),
		slog.Int("mr_number", req.MRNumber),
		slog.String("comment_id", req.CommentID),
	)...)

	noteID, err := strconv.Atoi(req.CommentID)
	if err != nil {
		return fmt.Errorf("invalid comment ID: %w", err)
	}

	resp, err := p.client.Notes.DeleteMergeRequestNote(req.RepoFullName, req.MRNumber, noteID)
	if err != nil {
		return p.handleError(err, resp, "delete comment")
	}

	p.logger.Info("comment deleted", traceid.LogArgs(ctx,
		slog.String("project", req.RepoFullName),
		slog.Int("mr_number", req.MRNumber),
		slog.String("comment_id", req.CommentID),
	)...)

	return nil
}

// ListComments lists all comments on a merge request.
func (p *GitLabProvider) ListComments(ctx context.Context, repoFullName string, mrNumber int) ([]*Comment, error) {
	p.logger.Info("listing comments", traceid.LogArgs(ctx,
		slog.String("project", repoFullName),
		slog.Int("mr_number", mrNumber),
	)...)

	notes, resp, err := p.client.Notes.ListMergeRequestNotes(repoFullName, mrNumber, nil)
	if err != nil {
		return nil, p.handleError(err, resp, "list comments")
	}

	comments := make([]*Comment, len(notes))
	for i, note := range notes {
		comments[i] = p.toComment(note, repoFullName, mrNumber)
	}

	return comments, nil
}

// toMergeRequest converts a GitLab MR to our domain model.
func (p *GitLabProvider) toMergeRequest(mr *gitlab.MergeRequest, repoFullName string) *MergeRequest {
	result := &MergeRequest{
		Provider:     "gitlab",
		RepoFullName: repoFullName,
		MRNumber:     mr.IID,
		Title:        mr.Title,
		Description:  mr.Description,
		Author:       mr.Author.Username,
		SourceBranch: mr.SourceBranch,
		TargetBranch: mr.TargetBranch,
		HeadSHA:      mr.SHA,
		State:        mapGitLabMRState(mr.State),
		WebURL:       mr.WebURL,
	}

	return result
}

// toComment converts a GitLab Note to our domain model.
func (p *GitLabProvider) toComment(note *gitlab.Note, repoFullName string, mrNumber int) *Comment {
	return &Comment{
		Provider:     "gitlab",
		RepoFullName: repoFullName,
		MRNumber:     mrNumber,
		CommentID:    strconv.Itoa(note.ID),
		Body:         note.Body,
		Author:       note.Author.Username,
		CreatedAt:    *note.CreatedAt,
	}
}

// mapGitLabMRState maps GitLab MR state to our domain state.
func mapGitLabMRState(state string) MergeRequestState {
	switch state {
	case "opened":
		return MRStateOpened
	case "closed":
		return MRStateClosed
	case "merged":
		return MRStateMerged
	default:
		return MRStateOpened
	}
}

// handleError handles GitLab API errors with retry awareness.
func (p *GitLabProvider) handleError(err error, resp *gitlab.Response, operation string) error {
	if resp != nil {
		switch resp.StatusCode {
		case http.StatusNotFound:
			return fmt.Errorf("%w: %s", ErrNotFound, operation)
		case http.StatusUnauthorized:
			return fmt.Errorf("%w: %s", ErrUnauthorized, operation)
		case http.StatusForbidden:
			return fmt.Errorf("%w: %s", ErrForbidden, operation)
		case http.StatusTooManyRequests:
			retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
			p.logger.Warn("rate limited",
				slog.String("operation", operation),
				slog.Duration("retry_after", retryAfter),
			)
			return fmt.Errorf("%w: %s, retry after %v", ErrRateLimited, operation, retryAfter)
		}
	}
	return fmt.Errorf("%s: %w", operation, err)
}

// parseRetryAfter parses the Retry-After header value.
func parseRetryAfter(value string) time.Duration {
	if value == "" {
		return 60 * time.Second // Default to 60 seconds
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		return time.Duration(seconds) * time.Second
	}
	return 60 * time.Second
}

// GetRepoToken returns the repository token for git operations.
func (p *GitLabProvider) GetRepoToken() string {
	return p.config.RepoToken
}

// GetBaseURL returns the base URL.
func (p *GitLabProvider) GetBaseURL() string {
	return p.config.BaseURL
}

// GetMergeRequestChanges retrieves the list of changed files in a merge request.
func (p *GitLabProvider) GetMergeRequestChanges(ctx context.Context, repoFullName string, mrNumber int) ([]string, error) {
	p.logger.Info("getting merge request changes", traceid.LogArgs(ctx,
		slog.String("project", repoFullName),
		slog.Int("mr_number", mrNumber),
	)...)

	changes, resp, err := p.client.MergeRequests.GetMergeRequestChanges(repoFullName, mrNumber, nil)
	if err != nil {
		return nil, p.handleError(err, resp, "get merge request changes")
	}

	files := make([]string, 0, len(changes.Changes))
	for _, change := range changes.Changes {
		files = append(files, change.NewPath)
	}

	return files, nil
}

// Close releases resources held by the provider.
func (p *GitLabProvider) Close() error {
	// GitLab client doesn't need explicit cleanup
	return nil
}

// ExtractProjectPath extracts owner/repo from a GitLab project path.
func ExtractProjectPath(projectPath string) (owner string, repo string) {
	parts := strings.SplitN(projectPath, "/", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return projectPath, ""
}

func init() {
	// Register GitLab provider factory
	RegisterProvider("gitlab", func(cfg Config) (Provider, error) {
		// Use default slog.Default for factory-created providers
		return NewGitLabProvider(cfg, slog.Default())
	})
}
