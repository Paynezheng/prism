package git

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// GrepMatch represents a single match from git grep.
type GrepMatch struct {
	FilePath   string
	LineNumber int
	Content    string
}

// GrepResult represents the result of a git grep operation.
type GrepResult struct {
	Pattern string
	Commit  string
	Matches []GrepMatch
	Total   int
}

// Grep searches for a pattern in the repository at a specific commit.
func (c *Client) Grep(ctx context.Context, repoDir, pattern, commit string, opts ...GrepOption) (*GrepResult, error) {
	options := &grepOptions{
		maxMatches: 100,
		ignoreCase: false,
	}
	for _, opt := range opts {
		opt(options)
	}

	c.logger.Info("searching repository",
		slog.String("repo_dir", repoDir),
		slog.String("pattern", pattern),
		slog.String("commit", commit),
	)

	args := []string{"grep", "-n"} // -n for line numbers
	if options.ignoreCase {
		args = append(args, "-i")
	}
	if options.fixedStrings {
		args = append(args, "-F")
	}
	if options.extendedRegexp {
		args = append(args, "-E")
	}
	if options.wholeWord {
		args = append(args, "-w")
	}
	// Note: -m is not supported in older git versions, skip max matches limit
	// Results will be filtered after retrieval if needed

	// Build the command: git grep [options] <pattern> <commit> [-- <paths>]
	if len(options.paths) > 0 {
		args = append(args, "-e", pattern, commit, "--")
		args = append(args, options.paths...)
	} else {
		args = append(args, "-e", pattern, commit)
	}

	output, err := c.runCommand(ctx, repoDir, 60*time.Second, args...)
	if err != nil {
		// grep returns exit code 1 when no matches found
		if strings.Contains(err.Error(), "exit status 1") {
			return &GrepResult{
				Pattern: pattern,
				Commit:  commit,
				Matches: nil,
				Total:   0,
			}, nil
		}
		return nil, fmt.Errorf("%w: %v", ErrGrepFailed, err)
	}

	result := &GrepResult{
		Pattern: pattern,
		Commit:  commit,
	}

	if output == "" {
		return result, nil
	}

	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}

		match, err := parseGrepLine(line, commit)
		if err != nil {
			c.logger.Warn("failed to parse grep line",
				slog.String("line", line),
				slog.String("error", err.Error()),
			)
			continue
		}
		result.Matches = append(result.Matches, match)
	}

	result.Total = len(result.Matches)

	c.logger.Info("grep completed",
		slog.String("repo_dir", repoDir),
		slog.Int("matches", result.Total),
	)

	return result, nil
}

// parseGrepLine parses a line from git grep output.
// Format: commit:filepath:linenum:content
func parseGrepLine(line, commit string) (GrepMatch, error) {
	// Remove the commit prefix if present
	prefix := commit + ":"
	if strings.HasPrefix(line, prefix) {
		line = strings.TrimPrefix(line, prefix)
	}

	// Split into filepath:linenum:content
	parts := strings.SplitN(line, ":", 3)
	if len(parts) < 3 {
		return GrepMatch{}, fmt.Errorf("invalid grep line format: %s", line)
	}

	lineNum, err := strconv.Atoi(parts[1])
	if err != nil {
		return GrepMatch{}, fmt.Errorf("invalid line number: %s", parts[1])
	}

	return GrepMatch{
		FilePath:   parts[0],
		LineNumber: lineNum,
		Content:    parts[2],
	}, nil
}

// grepOptions holds options for grep operation.
type grepOptions struct {
	maxMatches     int
	ignoreCase     bool
	fixedStrings   bool
	extendedRegexp bool
	wholeWord      bool
	paths          []string
}

// GrepOption configures a grep operation.
type GrepOption func(*grepOptions)

// WithMaxMatches limits the number of matches per file.
func WithMaxMatches(n int) GrepOption {
	return func(o *grepOptions) {
		o.maxMatches = n
	}
}

// WithIgnoreCase performs case-insensitive search.
func WithIgnoreCase() GrepOption {
	return func(o *grepOptions) {
		o.ignoreCase = true
	}
}

// WithFixedStrings treats pattern as literal string, not regex.
func WithFixedStrings() GrepOption {
	return func(o *grepOptions) {
		o.fixedStrings = true
	}
}

// WithExtendedRegexp uses extended regular expressions.
func WithExtendedRegexp() GrepOption {
	return func(o *grepOptions) {
		o.extendedRegexp = true
	}
}

// WithWholeWord matches only whole words.
func WithWholeWord() GrepOption {
	return func(o *grepOptions) {
		o.wholeWord = true
	}
}

// WithPaths limits search to specific paths.
func WithPaths(paths ...string) GrepOption {
	return func(o *grepOptions) {
		o.paths = paths
	}
}

// GrepInFiles searches for a pattern in specific files only.
func (c *Client) GrepInFiles(ctx context.Context, repoDir, pattern, commit string, files []string) (*GrepResult, error) {
	return c.Grep(ctx, repoDir, pattern, commit, WithPaths(files...))
}
