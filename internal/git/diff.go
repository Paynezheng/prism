package git

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// DiffResult represents the result of a git diff operation.
type DiffResult struct {
	FilePath  string
	OldPath   string // For renames
	Status    string // Added, Modified, Deleted, Renamed
	Additions int
	Deletions int
	Patch     string
	IsBinary  bool
}

// Diff returns the diff between two commits.
// Diff returns the diff between two commits.
// traceID is optional and used for logging correlation.
func (c *Client) Diff(ctx context.Context, repoDir, baseCommit, headCommit string) ([]DiffResult, error) {
	return c.DiffWithTraceID(ctx, "", repoDir, baseCommit, headCommit)
}

// DiffWithTraceID returns the diff between two commits with trace ID for logging.
func (c *Client) DiffWithTraceID(ctx context.Context, traceID, repoDir, baseCommit, headCommit string) ([]DiffResult, error) {
	logArgs := []any{
		slog.String("repo_dir", repoDir),
		slog.String("base", baseCommit),
		slog.String("head", headCommit),
	}
	if traceID != "" {
		logArgs = append([]any{slog.String("trace_id", traceID)}, logArgs...)
	}
	c.logger.Info("computing diff", logArgs...)

	// Get list of changed files with stats in one command
	nameStatusOutput, err := c.runCommand(ctx, repoDir, 60*time.Second,
		"diff", "--name-status", baseCommit, headCommit,
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDiffFailed, err)
	}

	if nameStatusOutput == "" {
		return nil, nil
	}

	// Get numstat for all files in one command (fixes N+1 issue)
	numstatOutput, err := c.runCommand(ctx, repoDir, 60*time.Second,
		"diff", "--numstat", baseCommit, headCommit,
	)
	if err != nil {
		c.logger.Warn("failed to get numstat",
			slog.String("error", err.Error()),
		)
	}
	numstatMap := c.parseNumstatBatch(numstatOutput)

	// Get all patches in one command (fixes N+1 issue)
	patchOutput, err := c.runCommand(ctx, repoDir, 120*time.Second,
		"diff", baseCommit, headCommit,
	)
	if err != nil {
		c.logger.Warn("failed to get patches",
			slog.String("error", err.Error()),
		)
	}
	patchMap := c.parsePatchBatch(patchOutput)

	var results []DiffResult
	lines := strings.Split(nameStatusOutput, "\n")

	for _, line := range lines {
		if line == "" {
			continue
		}

		result, err := c.parseDiffLineFast(line, numstatMap, patchMap)
		if err != nil {
			warnArgs := []any{
				slog.String("line", line),
				slog.String("error", err.Error()),
			}
			if traceID != "" {
				warnArgs = append([]any{slog.String("trace_id", traceID)}, warnArgs...)
			}
			c.logger.Warn("failed to parse diff line", warnArgs...)
			continue
		}
		results = append(results, result)
	}

	logArgs = []any{
		slog.String("repo_dir", repoDir),
		slog.Int("files_changed", len(results)),
	}
	if traceID != "" {
		logArgs = append([]any{slog.String("trace_id", traceID)}, logArgs...)
	}
	c.logger.Info("diff completed", logArgs...)

	return results, nil
}

// parseDiffLine parses a single line from git diff --name-status.
func (c *Client) parseDiffLine(ctx context.Context, repoDir, baseCommit, headCommit, line string) (DiffResult, error) {
	parts := strings.Fields(line)
	if len(parts) < 2 {
		return DiffResult{}, fmt.Errorf("invalid diff line: %s", line)
	}

	result := DiffResult{}
	statusCode := parts[0]

	switch {
	case statusCode == "A":
		result.Status = "Added"
		result.FilePath = parts[1]
	case statusCode == "D":
		result.Status = "Deleted"
		result.FilePath = parts[1]
	case statusCode == "M":
		result.Status = "Modified"
		result.FilePath = parts[1]
	case strings.HasPrefix(statusCode, "R"):
		result.Status = "Renamed"
		if len(parts) >= 3 {
			result.OldPath = parts[1]
			result.FilePath = parts[2]
		}
	case statusCode == "C":
		result.Status = "Copied"
		if len(parts) >= 3 {
			result.OldPath = parts[1]
			result.FilePath = parts[2]
		}
	default:
		result.Status = "Modified"
		result.FilePath = parts[1]
	}

	// Get stats for this file
	numstatOutput, err := c.runCommand(ctx, repoDir, 30*time.Second,
		"diff", "--numstat", baseCommit, headCommit, "--", result.FilePath,
	)
	if err == nil && numstatOutput != "" {
		c.parseNumstat(numstatOutput, &result)
	}

	// Get patch for this file
	patchOutput, err := c.runCommand(ctx, repoDir, 30*time.Second,
		"diff", baseCommit, headCommit, "--", result.FilePath,
	)
	if err == nil {
		result.Patch = patchOutput
	}

	return result, nil
}

// parseNumstat parses git diff --numstat output.
func (c *Client) parseNumstat(output string, result *DiffResult) {
	lines := strings.Split(output, "\n")
	if len(lines) == 0 {
		return
	}

	parts := strings.Fields(lines[0])
	if len(parts) < 2 {
		return
	}

	// Binary files show "-" for additions/deletions
	if parts[0] == "-" && parts[1] == "-" {
		result.IsBinary = true
		return
	}

	fmt.Sscanf(parts[0], "%d", &result.Additions)
	fmt.Sscanf(parts[1], "%d", &result.Deletions)
}

// numstatInfo holds parsed numstat information for a file.
type numstatInfo struct {
	Additions int
	Deletions int
	IsBinary  bool
}

// parseNumstatBatch parses batch numstat output into a map keyed by file path.
func (c *Client) parseNumstatBatch(output string) map[string]numstatInfo {
	result := make(map[string]numstatInfo)
	if output == "" {
		return result
	}

	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 3 {
			continue
		}

		filePath := parts[2]
		// Handle renames: old_path => new_path format
		if len(parts) >= 4 && parts[2] == "=>" {
			filePath = parts[3]
		}

		info := numstatInfo{}
		if parts[0] == "-" && parts[1] == "-" {
			info.IsBinary = true
		} else {
			fmt.Sscanf(parts[0], "%d", &info.Additions)
			fmt.Sscanf(parts[1], "%d", &info.Deletions)
		}
		result[filePath] = info
	}
	return result
}

// parsePatchBatch parses combined diff output into a map keyed by file path.
func (c *Client) parsePatchBatch(output string) map[string]string {
	result := make(map[string]string)
	if output == "" {
		return result
	}

	// Split by "diff --git" to separate patches for each file
	patches := strings.Split(output, "diff --git ")
	for _, patch := range patches {
		if patch == "" {
			continue
		}

		// Extract file path from "a/path b/path" line
		lines := strings.SplitN(patch, "\n", 2)
		if len(lines) < 1 {
			continue
		}

		// Parse "a/file b/file" header
		header := lines[0]
		parts := strings.Fields(header)
		if len(parts) >= 2 {
			// Extract path from b/path (destination)
			filePath := strings.TrimPrefix(parts[len(parts)-1], "b/")
			result[filePath] = "diff --git " + patch
		}
	}
	return result
}

// parseDiffLineFast parses a diff line using pre-fetched numstat and patch data.
func (c *Client) parseDiffLineFast(line string, numstatMap map[string]numstatInfo, patchMap map[string]string) (DiffResult, error) {
	parts := strings.Fields(line)
	if len(parts) < 2 {
		return DiffResult{}, fmt.Errorf("invalid diff line: %s", line)
	}

	result := DiffResult{}
	statusCode := parts[0]

	switch {
	case statusCode == "A":
		result.Status = "Added"
		result.FilePath = parts[1]
	case statusCode == "D":
		result.Status = "Deleted"
		result.FilePath = parts[1]
	case statusCode == "M":
		result.Status = "Modified"
		result.FilePath = parts[1]
	case strings.HasPrefix(statusCode, "R"):
		result.Status = "Renamed"
		if len(parts) >= 3 {
			result.OldPath = parts[1]
			result.FilePath = parts[2]
		}
	case statusCode == "C":
		result.Status = "Copied"
		if len(parts) >= 3 {
			result.OldPath = parts[1]
			result.FilePath = parts[2]
		}
	default:
		result.Status = "Modified"
		result.FilePath = parts[1]
	}

	// Get stats from pre-fetched map
	if info, ok := numstatMap[result.FilePath]; ok {
		result.Additions = info.Additions
		result.Deletions = info.Deletions
		result.IsBinary = info.IsBinary
	}

	// Get patch from pre-fetched map
	if patch, ok := patchMap[result.FilePath]; ok {
		result.Patch = patch
	}

	return result, nil
}

// DiffFiles returns just the list of changed files between two commits.
func (c *Client) DiffFiles(ctx context.Context, repoDir, baseCommit, headCommit string) ([]string, error) {
	output, err := c.runCommand(ctx, repoDir, 30*time.Second,
		"diff", "--name-only", baseCommit, headCommit,
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDiffFailed, err)
	}

	if output == "" {
		return nil, nil
	}
	return strings.Split(output, "\n"), nil
}

// DiffStat returns a summary of changes between two commits.
func (c *Client) DiffStat(ctx context.Context, repoDir, baseCommit, headCommit string) (string, error) {
	output, err := c.runCommand(ctx, repoDir, 30*time.Second,
		"diff", "--stat", baseCommit, headCommit,
	)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDiffFailed, err)
	}
	return output, nil
}
