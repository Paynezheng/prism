package git

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Clone clones a repository using token authentication.
// The repoURL should be an HTTPS URL without credentials.
// The token is injected into the URL as oauth2:<token>@host.
func (c *Client) Clone(ctx context.Context, traceID, repoURL, repoFullName, token string) (string, error) {
	// Build authenticated URL
	authURL, err := c.buildAuthURL(repoURL, token)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrCloneFailed, err)
	}

	// Create work directory
	repoDir := c.RepoDir(traceID, repoFullName)
	if err := os.MkdirAll(filepath.Dir(repoDir), 0755); err != nil {
		return "", fmt.Errorf("create parent dir: %w", err)
	}

	c.logger.Info("cloning repository",
		slog.String("trace_id", traceID),
		slog.String("repo", repoFullName),
		slog.String("target_dir", repoDir),
	)

	// Clone with depth 1 for efficiency
	_, err = c.runCommand(ctx, "", c.config.CloneTimeout,
		"clone", "--depth", "1", authURL, repoDir,
	)
	if err != nil {
		// Clean up partial clone on failure
		if removeErr := os.RemoveAll(repoDir); removeErr != nil {
			c.logger.Warn("failed to cleanup partial clone",
				slog.String("trace_id", traceID),
				slog.String("repo_dir", repoDir),
				slog.String("error", removeErr.Error()),
			)
		}
		return "", fmt.Errorf("%w: %v", ErrCloneFailed, err)
	}

	c.logger.Info("clone completed",
		slog.String("trace_id", traceID),
		slog.String("repo", repoFullName),
	)

	return repoDir, nil
}

// Fetch fetches updates from the remote, optionally for a specific ref.
// traceID is optional and used for logging correlation.
func (c *Client) Fetch(ctx context.Context, repoDir, token string, refs ...string) error {
	return c.FetchWithTraceID(ctx, "", repoDir, token, refs...)
}

// FetchWithTraceID fetches updates from the remote with trace ID for logging.
func (c *Client) FetchWithTraceID(ctx context.Context, traceID, repoDir, token string, refs ...string) error {
	// Get the current remote URL to inject token
	remoteURL, err := c.runCommand(ctx, repoDir, 10*time.Second, "remote", "get-url", "origin")
	if err != nil {
		return fmt.Errorf("get remote URL: %w", err)
	}

	// Build authenticated URL
	authURL, err := c.buildAuthURL(remoteURL, token)
	if err != nil {
		return fmt.Errorf("build auth URL: %w", err)
	}

	// Temporarily set the authenticated remote URL
	_, err = c.runCommand(ctx, repoDir, 10*time.Second, "remote", "set-url", "origin", authURL)
	if err != nil {
		return fmt.Errorf("set remote URL: %w", err)
	}

	// Restore original URL after fetch
	defer func() {
		_, _ = c.runCommand(ctx, repoDir, 10*time.Second, "remote", "set-url", "origin", remoteURL)
	}()

	logArgs := []any{
		slog.String("repo_dir", repoDir),
		slog.Any("refs", refs),
	}
	if traceID != "" {
		logArgs = append([]any{slog.String("trace_id", traceID)}, logArgs...)
	}
	c.logger.Info("fetching repository", logArgs...)

	args := []string{"fetch", "origin"}
	if len(refs) > 0 {
		args = append(args, refs...)
	}

	_, err = c.runCommand(ctx, repoDir, c.config.CloneTimeout, args...)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrFetchFailed, err)
	}

	logArgs = []any{slog.String("repo_dir", repoDir)}
	if traceID != "" {
		logArgs = append([]any{slog.String("trace_id", traceID)}, logArgs...)
	}
	c.logger.Info("fetch completed", logArgs...)

	return nil
}

// Checkout checks out a specific ref (branch, tag, or commit).
func (c *Client) Checkout(ctx context.Context, repoDir, ref string) error {
	c.logger.Info("checking out ref",
		slog.String("repo_dir", repoDir),
		slog.String("ref", ref),
	)

	_, err := c.runCommand(ctx, repoDir, 30*time.Second, "checkout", ref)
	if err != nil {
		return fmt.Errorf("checkout %s: %w", ref, err)
	}

	return nil
}

// FetchMergeRequestRefs fetches the source and target branches for a merge request.
func (c *Client) FetchMergeRequestRefs(ctx context.Context, repoDir, token, sourceBranch, targetBranch string) error {
	// Fetch both branches
	refs := []string{
		fmt.Sprintf("+refs/heads/%s:refs/remotes/origin/%s", sourceBranch, sourceBranch),
		fmt.Sprintf("+refs/heads/%s:refs/remotes/origin/%s", targetBranch, targetBranch),
	}

	return c.Fetch(ctx, repoDir, token, refs...)
}

// FetchGitLabMergeRequest fetches GitLab MR refs (refs/merge-requests/<id>/head and /merge).
// This is the preferred method for GitLab as MR branches may be deleted after merge.
func (c *Client) FetchGitLabMergeRequest(ctx context.Context, repoDir, token string, mrNumber int) error {
	refs := []string{
		fmt.Sprintf("+refs/merge-requests/%d/head:refs/remotes/origin/mr/%d/head", mrNumber, mrNumber),
		fmt.Sprintf("+refs/merge-requests/%d/merge:refs/remotes/origin/mr/%d/merge", mrNumber, mrNumber),
	}

	return c.Fetch(ctx, repoDir, token, refs...)
}

// buildAuthURL injects oauth2 token into an HTTP/HTTPS URL.
func (c *Client) buildAuthURL(repoURL, token string) (string, error) {
	parsed, err := url.Parse(repoURL)
	if err != nil {
		return "", fmt.Errorf("parse URL: %w", err)
	}

	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return "", fmt.Errorf("only HTTP/HTTPS URLs are supported, got: %s", parsed.Scheme)
	}

	// Use oauth2 as username with token as password
	parsed.User = url.UserPassword("oauth2", token)

	return parsed.String(), nil
}

// IsCloned checks if a repository is already cloned.
func (c *Client) IsCloned(traceID, repoFullName string) bool {
	repoDir := c.RepoDir(traceID, repoFullName)
	gitDir := filepath.Join(repoDir, ".git")
	info, err := os.Stat(gitDir)
	return err == nil && info.IsDir()
}

// GetRepoInfo extracts repository info from a URL.
func GetRepoInfo(repoURL string) (host string, fullName string, err error) {
	parsed, err := url.Parse(repoURL)
	if err != nil {
		return "", "", fmt.Errorf("parse URL: %w", err)
	}

	host = parsed.Host
	path := strings.TrimPrefix(parsed.Path, "/")
	path = strings.TrimSuffix(path, ".git")
	fullName = path

	return host, fullName, nil
}
