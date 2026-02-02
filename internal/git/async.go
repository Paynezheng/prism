// Package git provides git operations via the git CLI.
// This file contains async wrappers for long-running git operations.
package git

import (
	"context"
	"time"

	"github.com/paynezheng/ai-review-v2/internal/executor"
	"github.com/paynezheng/ai-review-v2/internal/pkg/traceid"
)

// AsyncClone returns an AsyncCall for cloning a repository.
// The async result will be stored in task.Data["async_clone_{repoFullName}"]
// with value map[string]any{"repo_dir": string}.
func (c *Client) AsyncClone(traceID, repoURL, repoFullName, token string) *executor.AsyncCall {
	callID := "clone_" + sanitizeCallID(repoFullName)
	return &executor.AsyncCall{
		ID:      callID,
		Timeout: c.config.CloneTimeout,
		Handler: func(ctx context.Context) (any, error) {
			ctx = traceid.WithTraceID(ctx, traceID)
			repoDir, err := c.Clone(ctx, traceID, repoURL, repoFullName, token)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"repo_dir":       repoDir,
				"repo_full_name": repoFullName,
				"trace_id":       traceID,
			}, nil
		},
	}
}

// AsyncFetch returns an AsyncCall for fetching repository updates.
// The async result will be stored in task.Data["async_fetch_{traceID}"].
func (c *Client) AsyncFetch(traceID, repoDir, token string, refs ...string) *executor.AsyncCall {
	callID := "fetch_" + sanitizeCallID(traceID)
	return &executor.AsyncCall{
		ID:      callID,
		Timeout: c.config.CloneTimeout,
		Handler: func(ctx context.Context) (any, error) {
			ctx = traceid.WithTraceID(ctx, traceID)
			err := c.FetchWithTraceID(ctx, traceID, repoDir, token, refs...)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"repo_dir": repoDir,
				"refs":     refs,
			}, nil
		},
	}
}

// AsyncFetchWithTimeout returns an AsyncCall with custom timeout for fetching.
func (c *Client) AsyncFetchWithTimeout(traceID, repoDir, token string, timeout time.Duration, refs ...string) *executor.AsyncCall {
	call := c.AsyncFetch(traceID, repoDir, token, refs...)
	call.Timeout = timeout
	return call
}

// AsyncFetchMergeRequestRefs returns an AsyncCall for fetching MR source and target branches.
func (c *Client) AsyncFetchMergeRequestRefs(traceID, repoDir, token, sourceBranch, targetBranch string) *executor.AsyncCall {
	callID := "fetch_mr_refs_" + sanitizeCallID(traceID)
	return &executor.AsyncCall{
		ID:      callID,
		Timeout: c.config.CloneTimeout,
		Handler: func(ctx context.Context) (any, error) {
			ctx = traceid.WithTraceID(ctx, traceID)
			err := c.FetchMergeRequestRefs(ctx, repoDir, token, sourceBranch, targetBranch)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"source_branch": sourceBranch,
				"target_branch": targetBranch,
			}, nil
		},
	}
}

// AsyncFetchGitLabMergeRequest returns an AsyncCall for fetching GitLab MR refs.
func (c *Client) AsyncFetchGitLabMergeRequest(traceID, repoDir, token string, mrNumber int) *executor.AsyncCall {
	callID := "fetch_gitlab_mr_" + sanitizeCallID(traceID)
	return &executor.AsyncCall{
		ID:      callID,
		Timeout: c.config.CloneTimeout,
		Handler: func(ctx context.Context) (any, error) {
			ctx = traceid.WithTraceID(ctx, traceID)
			err := c.FetchGitLabMergeRequest(ctx, repoDir, token, mrNumber)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"mr_number": mrNumber,
				"head_ref":  "origin/mr/" + string(rune(mrNumber+'0')) + "/head",
			}, nil
		},
	}
}

// AsyncDiff returns an AsyncCall for computing diffs between commits.
// The async result will be stored in task.Data["async_diff_{traceID}"]
// with value []DiffResult.
func (c *Client) AsyncDiff(traceID, repoDir, baseCommit, headCommit string) *executor.AsyncCall {
	callID := "diff_" + sanitizeCallID(traceID)
	return &executor.AsyncCall{
		ID:      callID,
		Timeout: 2 * time.Minute,
		Handler: func(ctx context.Context) (any, error) {
			ctx = traceid.WithTraceID(ctx, traceID)
			results, err := c.DiffWithTraceID(ctx, traceID, repoDir, baseCommit, headCommit)
			if err != nil {
				return nil, err
			}
			return results, nil
		},
	}
}

// AsyncDiffWithTimeout returns an AsyncCall with custom timeout for diff.
func (c *Client) AsyncDiffWithTimeout(traceID, repoDir, baseCommit, headCommit string, timeout time.Duration) *executor.AsyncCall {
	call := c.AsyncDiff(traceID, repoDir, baseCommit, headCommit)
	call.Timeout = timeout
	return call
}

// AsyncGrep returns an AsyncCall for searching code in repository.
// The async result will be stored in task.Data["async_grep_{traceID}"]
// with value *GrepResult.
func (c *Client) AsyncGrep(traceID, repoDir, pattern, commit string, opts ...GrepOption) *executor.AsyncCall {
	callID := "grep_" + sanitizeCallID(traceID)
	return &executor.AsyncCall{
		ID:      callID,
		Timeout: 60 * time.Second,
		Handler: func(ctx context.Context) (any, error) {
			ctx = traceid.WithTraceID(ctx, traceID)
			result, err := c.Grep(ctx, repoDir, pattern, commit, opts...)
			if err != nil {
				return nil, err
			}
			return result, nil
		},
	}
}

// AsyncGrepWithTimeout returns an AsyncCall with custom timeout for grep.
func (c *Client) AsyncGrepWithTimeout(traceID, repoDir, pattern, commit string, timeout time.Duration, opts ...GrepOption) *executor.AsyncCall {
	call := c.AsyncGrep(traceID, repoDir, pattern, commit, opts...)
	call.Timeout = timeout
	return call
}

// AsyncCleanup returns an AsyncCall for cleanup operations.
// Cleanup is usually fast but can be async for consistency.
func (c *Client) AsyncCleanup(traceID string) *executor.AsyncCall {
	callID := "cleanup_" + sanitizeCallID(traceID)
	return &executor.AsyncCall{
		ID:      callID,
		Timeout: 30 * time.Second,
		Handler: func(ctx context.Context) (any, error) {
			err := c.Cleanup(ctx, traceID)
			return nil, err
		},
	}
}

// sanitizeCallID replaces characters that are not safe for use in IDs.
func sanitizeCallID(s string) string {
	result := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			result = append(result, c)
		} else {
			result = append(result, '_')
		}
	}
	return string(result)
}

// SanitizeCallIDForTest exports sanitizeCallID for testing purposes.
func SanitizeCallIDForTest(s string) string {
	return sanitizeCallID(s)
}

// AsyncCallResult extracts the result from task.Data for a specific async call.
// Returns nil if the result is not found.
func AsyncCallResult(taskData map[string]any, callID string) any {
	return taskData["async_"+callID]
}

// AsyncCloneResult extracts clone result from task.Data.
// Returns repo_dir string and ok bool.
func AsyncCloneResult(taskData map[string]any, repoFullName string) (repoDir string, ok bool) {
	callID := "clone_" + sanitizeCallID(repoFullName)
	result := AsyncCallResult(taskData, callID)
	if result == nil {
		return "", false
	}
	m, ok := result.(map[string]any)
	if !ok {
		return "", false
	}
	repoDir, ok = m["repo_dir"].(string)
	return repoDir, ok
}

// AsyncDiffResult extracts diff result from task.Data.
// Returns []DiffResult and ok bool.
func AsyncDiffResult(taskData map[string]any, traceID string) (results []DiffResult, ok bool) {
	callID := "diff_" + sanitizeCallID(traceID)
	result := AsyncCallResult(taskData, callID)
	if result == nil {
		return nil, false
	}
	results, ok = result.([]DiffResult)
	return results, ok
}

// AsyncGrepResult extracts grep result from task.Data.
// Returns *GrepResult and ok bool.
func AsyncGrepResultFromData(taskData map[string]any, traceID string) (result *GrepResult, ok bool) {
	callID := "grep_" + sanitizeCallID(traceID)
	r := AsyncCallResult(taskData, callID)
	if r == nil {
		return nil, false
	}
	result, ok = r.(*GrepResult)
	return result, ok
}
