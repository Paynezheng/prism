package git

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Client provides git operations via the git CLI.
type Client struct {
	config Config
	logger *slog.Logger
}

// NewClient creates a new git client.
func NewClient(cfg Config, logger *slog.Logger) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	// Verify git is available
	if _, err := exec.LookPath("git"); err != nil {
		return nil, ErrGitNotFound
	}

	// Ensure repos directory exists
	if err := os.MkdirAll(cfg.ReposDir, 0755); err != nil {
		return nil, fmt.Errorf("create repos dir: %w", err)
	}

	return &Client{
		config: cfg,
		logger: logger,
	}, nil
}

// runCommand executes a git command with timeout and returns output.
func (c *Client) runCommand(ctx context.Context, dir string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	c.logger.Debug("executing git command",
		slog.String("dir", dir),
		slog.Any("args", args),
	)

	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return "", ErrCommandTimeout
	}
	if err != nil {
		c.logger.Warn("git command failed",
			slog.String("error", err.Error()),
			slog.String("stderr", stderr.String()),
		)
		return "", fmt.Errorf("%w: %s", ErrCommandFailed, stderr.String())
	}

	return strings.TrimSpace(stdout.String()), nil
}

// WorkDir returns the path to the work directory for a given trace ID.
func (c *Client) WorkDir(traceID string) string {
	return filepath.Join(c.config.ReposDir, traceID)
}

// RepoDir returns the path to the repository directory.
func (c *Client) RepoDir(traceID, repoFullName string) string {
	return filepath.Join(c.WorkDir(traceID), repoFullName)
}

// ReadFile reads a file from the repository at a specific commit.
func (c *Client) ReadFile(ctx context.Context, repoDir, commit, filePath string) ([]byte, error) {
	ref := fmt.Sprintf("%s:%s", commit, filePath)
	output, err := c.runCommand(ctx, repoDir, 30*time.Second, "show", ref)
	if err != nil {
		if strings.Contains(err.Error(), "does not exist") {
			return nil, ErrFileNotFound
		}
		return nil, fmt.Errorf("%w: %v", ErrReadFailed, err)
	}
	return []byte(output), nil
}

// ListFiles lists files in a directory at a specific commit.
func (c *Client) ListFiles(ctx context.Context, repoDir, commit, path string) ([]string, error) {
	args := []string{"ls-tree", "--name-only", commit}
	if path != "" {
		args = append(args, path)
	}

	output, err := c.runCommand(ctx, repoDir, 30*time.Second, args...)
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}

	if output == "" {
		return nil, nil
	}
	return strings.Split(output, "\n"), nil
}

// GetCurrentCommit returns the current HEAD commit SHA.
func (c *Client) GetCurrentCommit(ctx context.Context, repoDir string) (string, error) {
	return c.runCommand(ctx, repoDir, 10*time.Second, "rev-parse", "HEAD")
}

// Config returns the client configuration.
func (c *Client) GetConfig() Config {
	return c.config
}
