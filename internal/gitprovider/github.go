package gitprovider

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/go-github/v60/github"
	"github.com/paynezheng/ai-review-v2/internal/pkg/traceid"
)

// GitHubProvider implements Provider for GitHub.
type GitHubProvider struct {
	client *github.Client
	config Config
	logger *slog.Logger
}

// NewGitHubProvider creates a new GitHub provider.
func NewGitHubProvider(cfg Config, logger *slog.Logger) (*GitHubProvider, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	// Create HTTP client with timeout
	httpClient := &http.Client{
		Timeout: cfg.Timeout,
	}

	// Create GitHub client
	client := github.NewClient(httpClient).WithAuthToken(cfg.APIToken)

	// Set base URL for GitHub Enterprise
	if cfg.BaseURL != "" && cfg.BaseURL != "https://api.github.com" {
		var err error
		client, err = client.WithEnterpriseURLs(cfg.BaseURL, cfg.BaseURL)
		if err != nil {
			return nil, fmt.Errorf("configure github enterprise: %w", err)
		}
	}

	return &GitHubProvider{
		client: client,
		config: cfg,
		logger: logger,
	}, nil
}

// Name returns the provider name.
func (p *GitHubProvider) Name() string {
	return "github"
}

// GetRepository retrieves repository information.
func (p *GitHubProvider) GetRepository(ctx context.Context, repoFullName string) (*Repository, error) {
	owner, repo := splitRepoFullName(repoFullName)
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("invalid repo full name: %s", repoFullName)
	}

	p.logger.Info("getting repository", traceid.LogArgs(ctx,
		slog.String("owner", owner),
		slog.String("repo", repo),
	)...)

	repository, resp, err := p.client.Repositories.Get(ctx, owner, repo)
	if err != nil {
		return nil, p.handleError(err, resp, "get repository")
	}

	defaultBranch := ""
	if repository.DefaultBranch != nil {
		defaultBranch = *repository.DefaultBranch
	}

	return &Repository{
		Provider:      "github",
		ProjectID:     strconv.FormatInt(*repository.ID, 10),
		FullName:      *repository.FullName,
		CloneURL:      *repository.CloneURL,
		DefaultBranch: defaultBranch,
		WebURL:        *repository.HTMLURL,
	}, nil
}

// GetMergeRequest retrieves a pull request (GitHub calls them PRs, we call them MRs for consistency).
func (p *GitHubProvider) GetMergeRequest(ctx context.Context, repoFullName string, prNumber int) (*MergeRequest, error) {
	owner, repo := splitRepoFullName(repoFullName)
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("invalid repo full name: %s", repoFullName)
	}

	p.logger.Info("getting pull request", traceid.LogArgs(ctx,
		slog.String("owner", owner),
		slog.String("repo", repo),
		slog.Int("pr_number", prNumber),
	)...)

	pr, resp, err := p.client.PullRequests.Get(ctx, owner, repo, prNumber)
	if err != nil {
		return nil, p.handleError(err, resp, "get pull request")
	}

	return p.toMergeRequest(pr, repoFullName), nil
}

// GetMergeRequestChanges retrieves the list of changed files in a pull request.
func (p *GitHubProvider) GetMergeRequestChanges(ctx context.Context, repoFullName string, prNumber int) ([]string, error) {
	owner, repo := splitRepoFullName(repoFullName)
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("invalid repo full name: %s", repoFullName)
	}

	p.logger.Info("getting pull request files", traceid.LogArgs(ctx,
		slog.String("owner", owner),
		slog.String("repo", repo),
		slog.Int("pr_number", prNumber),
	)...)

	// Use pagination to get all files (GitHub limits to 30 per page by default, max 100)
	var allFiles []string
	opts := &github.ListOptions{
		PerPage: 100, // Max allowed per page
		Page:    1,
	}

	for {
		files, resp, err := p.client.PullRequests.ListFiles(ctx, owner, repo, prNumber, opts)
		if err != nil {
			return nil, p.handleError(err, resp, "list pull request files")
		}

		for _, file := range files {
			allFiles = append(allFiles, *file.Filename)
		}

		// Check if there are more pages
		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}

	p.logger.Info("pull request files retrieved", traceid.LogArgs(ctx,
		slog.String("owner", owner),
		slog.String("repo", repo),
		slog.Int("pr_number", prNumber),
		slog.Int("file_count", len(allFiles)),
	)...)

	return allFiles, nil
}

// CreateComment creates a comment on a pull request.
func (p *GitHubProvider) CreateComment(ctx context.Context, req CreateCommentRequest) (*Comment, error) {
	owner, repo := splitRepoFullName(req.RepoFullName)
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("invalid repo full name: %s", req.RepoFullName)
	}

	p.logger.Info("creating comment", traceid.LogArgs(ctx,
		slog.String("owner", owner),
		slog.String("repo", repo),
		slog.Int("pr_number", req.MRNumber),
	)...)

	comment := &github.IssueComment{
		Body: github.String(req.Body),
	}

	created, resp, err := p.client.Issues.CreateComment(ctx, owner, repo, req.MRNumber, comment)
	if err != nil {
		return nil, p.handleError(err, resp, "create comment")
	}

	p.logger.Info("comment created", traceid.LogArgs(ctx,
		slog.String("owner", owner),
		slog.String("repo", repo),
		slog.Int("pr_number", req.MRNumber),
		slog.Int64("comment_id", *created.ID),
	)...)

	return p.toComment(created, req.RepoFullName, req.MRNumber), nil
}

// UpdateComment updates an existing comment.
func (p *GitHubProvider) UpdateComment(ctx context.Context, req UpdateCommentRequest) (*Comment, error) {
	owner, repo := splitRepoFullName(req.RepoFullName)
	if owner == "" || repo == "" {
		return nil, fmt.Errorf("invalid repo full name: %s", req.RepoFullName)
	}

	commentID, err := strconv.ParseInt(req.CommentID, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid comment ID: %w", err)
	}

	p.logger.Info("updating comment", traceid.LogArgs(ctx,
		slog.String("owner", owner),
		slog.String("repo", repo),
		slog.Int("pr_number", req.MRNumber),
		slog.Int64("comment_id", commentID),
	)...)

	comment := &github.IssueComment{
		Body: github.String(req.Body),
	}

	updated, resp, err := p.client.Issues.EditComment(ctx, owner, repo, commentID, comment)
	if err != nil {
		return nil, p.handleError(err, resp, "update comment")
	}

	p.logger.Info("comment updated", traceid.LogArgs(ctx,
		slog.String("owner", owner),
		slog.String("repo", repo),
		slog.Int("pr_number", req.MRNumber),
		slog.Int64("comment_id", commentID),
	)...)

	return p.toComment(updated, req.RepoFullName, req.MRNumber), nil
}

// DeleteComment deletes a comment.
func (p *GitHubProvider) DeleteComment(ctx context.Context, req DeleteCommentRequest) error {
	owner, repo := splitRepoFullName(req.RepoFullName)
	if owner == "" || repo == "" {
		return fmt.Errorf("invalid repo full name: %s", req.RepoFullName)
	}

	commentID, err := strconv.ParseInt(req.CommentID, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid comment ID: %w", err)
	}

	p.logger.Info("deleting comment", traceid.LogArgs(ctx,
		slog.String("owner", owner),
		slog.String("repo", repo),
		slog.Int("pr_number", req.MRNumber),
		slog.Int64("comment_id", commentID),
	)...)

	resp, err := p.client.Issues.DeleteComment(ctx, owner, repo, commentID)
	if err != nil {
		return p.handleError(err, resp, "delete comment")
	}

	p.logger.Info("comment deleted", traceid.LogArgs(ctx,
		slog.String("owner", owner),
		slog.String("repo", repo),
		slog.Int("pr_number", req.MRNumber),
		slog.Int64("comment_id", commentID),
	)...)

	return nil
}

// toMergeRequest converts a GitHub PR to our domain model.
func (p *GitHubProvider) toMergeRequest(pr *github.PullRequest, repoFullName string) *MergeRequest {
	state := MRStateOpened
	if pr.GetState() == "closed" {
		if pr.GetMerged() {
			state = MRStateMerged
		} else {
			state = MRStateClosed
		}
	}

	return &MergeRequest{
		Provider:     "github",
		RepoFullName: repoFullName,
		MRNumber:     pr.GetNumber(),
		Title:        pr.GetTitle(),
		Description:  pr.GetBody(),
		Author:       pr.GetUser().GetLogin(),
		SourceBranch: pr.GetHead().GetRef(),
		TargetBranch: pr.GetBase().GetRef(),
		HeadSHA:      pr.GetHead().GetSHA(),
		State:        state,
		WebURL:       pr.GetHTMLURL(),
	}
}

// toComment converts a GitHub IssueComment to our domain model.
func (p *GitHubProvider) toComment(comment *github.IssueComment, repoFullName string, prNumber int) *Comment {
	return &Comment{
		Provider:     "github",
		RepoFullName: repoFullName,
		MRNumber:     prNumber,
		CommentID:    strconv.FormatInt(*comment.ID, 10),
		Body:         comment.GetBody(),
		Author:       comment.GetUser().GetLogin(),
		CreatedAt:    comment.GetCreatedAt().Time,
	}
}

// handleError handles GitHub API errors.
func (p *GitHubProvider) handleError(err error, resp *github.Response, operation string) error {
	if resp != nil {
		switch resp.StatusCode {
		case http.StatusNotFound:
			return fmt.Errorf("%w: %s", ErrNotFound, operation)
		case http.StatusUnauthorized:
			return fmt.Errorf("%w: %s", ErrUnauthorized, operation)
		case http.StatusForbidden:
			// Check for rate limiting
			if resp.Rate.Remaining == 0 {
				resetTime := resp.Rate.Reset.Time
				retryAfter := time.Until(resetTime)
				p.logger.Warn("rate limited",
					slog.String("operation", operation),
					slog.Duration("retry_after", retryAfter),
					slog.Time("reset_at", resetTime),
				)
				return fmt.Errorf("%w: %s, retry after %v", ErrRateLimited, operation, retryAfter)
			}
			return fmt.Errorf("%w: %s", ErrForbidden, operation)
		case http.StatusTooManyRequests:
			return fmt.Errorf("%w: %s", ErrRateLimited, operation)
		}
	}
	return fmt.Errorf("%s: %w", operation, err)
}

// GetRepoToken returns the repository token for git operations.
func (p *GitHubProvider) GetRepoToken() string {
	return p.config.RepoToken
}

// GetBaseURL returns the base URL.
func (p *GitHubProvider) GetBaseURL() string {
	if p.config.BaseURL == "" {
		return "https://github.com"
	}
	return p.config.BaseURL
}

// Close releases resources held by the provider.
func (p *GitHubProvider) Close() error {
	// GitHub client doesn't need explicit cleanup
	return nil
}

// splitRepoFullName splits "owner/repo" into owner and repo.
func splitRepoFullName(fullName string) (owner, repo string) {
	parts := strings.SplitN(fullName, "/", 2)
	if len(parts) != 2 {
		return "", ""
	}
	return parts[0], parts[1]
}

func init() {
	// Register GitHub provider factory
	RegisterProvider("github", func(cfg Config) (Provider, error) {
		return NewGitHubProvider(cfg, slog.Default())
	})
}
