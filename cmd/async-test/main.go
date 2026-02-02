package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/paynezheng/ai-review-v2/internal/executor"
	"github.com/paynezheng/ai-review-v2/internal/git"
	"github.com/paynezheng/ai-review-v2/internal/gitprovider"
)

func main() {
	// Setup logger
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))
	slog.SetDefault(logger)

	ctx := context.Background()

	// GitLab configuration
	gitlabCfg := gitprovider.Config{
		Name:          "gitlab",
		BaseURL:       "http://127.0.0.1:6642",
		RepoToken:     "glpat-gg1XxZU9zhQWLxhZbr1l4286MQp1OjEH.01.0w1tibtx7",
		APIToken:      "glpat-d16LY7UNr54RwdBrcFcv7m86MQp1OjMH.01.0w1hf220v",
		WebhookSecret: "",
		Timeout:       30 * time.Second,
	}

	fmt.Println("========================================")
	fmt.Println("Testing Git Async Operations")
	fmt.Println("========================================")

	// Create git client
	gitCfg := git.Config{
		ReposDir:     "/tmp/ai-review-async-test",
		CloneTimeout: 2 * time.Minute,
	}
	gitClient, err := git.NewClient(gitCfg, logger)
	if err != nil {
		fmt.Printf("❌ Failed to create git client: %v\n", err)
		os.Exit(1)
	}

	// Test parameters
	traceID := fmt.Sprintf("async-test-%d", time.Now().Unix())
	repoURL := fmt.Sprintf("%s/root/opengauss.git", gitlabCfg.BaseURL)
	repoFullName := "root/opengauss"
	mrNumber := 8

	// ============================================
	// Test 1: Async Clone
	// ============================================
	fmt.Println("\n[Test 1] Testing Async Clone...")
	fmt.Println("  Creating AsyncCall for clone...")

	asyncClone := gitClient.AsyncClone(traceID, repoURL, repoFullName, gitlabCfg.RepoToken)
	fmt.Printf("  ✅ AsyncCall created: ID=%s, Timeout=%v\n", asyncClone.ID, asyncClone.Timeout)

	// Execute the async call directly (simulating executor behavior)
	fmt.Println("  Executing clone asynchronously...")
	start := time.Now()

	var cloneResult any
	var cloneErr error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		cloneResult, cloneErr = asyncClone.Handler(ctx)
	}()

	fmt.Println("  ⏳ Clone started, worker thread released immediately")
	wg.Wait()
	elapsed := time.Since(start)

	if cloneErr != nil {
		fmt.Printf("  ❌ Clone failed: %v\n", cloneErr)
		os.Exit(1)
	}

	resultMap := cloneResult.(map[string]any)
	repoDir := resultMap["repo_dir"].(string)
	fmt.Printf("  ✅ Clone completed in %v\n", elapsed)
	fmt.Printf("     repo_dir: %s\n", repoDir)

	// ============================================
	// Test 2: Async Fetch GitLab MR
	// ============================================
	fmt.Println("\n[Test 2] Testing Async Fetch GitLab MR...")

	asyncFetch := gitClient.AsyncFetchGitLabMergeRequest(traceID, repoDir, gitlabCfg.RepoToken, mrNumber)
	fmt.Printf("  ✅ AsyncCall created: ID=%s, Timeout=%v\n", asyncFetch.ID, asyncFetch.Timeout)

	start = time.Now()
	var fetchResult any
	var fetchErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		fetchResult, fetchErr = asyncFetch.Handler(ctx)
	}()
	wg.Wait()
	elapsed = time.Since(start)

	if fetchErr != nil {
		fmt.Printf("  ❌ Fetch failed: %v\n", fetchErr)
	} else {
		fmt.Printf("  ✅ Fetch completed in %v\n", elapsed)
		fmt.Printf("     result: %v\n", fetchResult)
	}

	// Also fetch target branch
	asyncFetchTarget := gitClient.AsyncFetch(traceID, repoDir, gitlabCfg.RepoToken,
		"+refs/heads/master:refs/remotes/origin/master")
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, fetchErr = asyncFetchTarget.Handler(ctx)
	}()
	wg.Wait()

	if fetchErr != nil {
		fmt.Printf("  ❌ Fetch target failed: %v\n", fetchErr)
	} else {
		fmt.Printf("  ✅ Fetched target branch (master)\n")
	}

	// ============================================
	// Test 3: Async Diff
	// ============================================
	fmt.Println("\n[Test 3] Testing Async Diff...")

	mrRef := fmt.Sprintf("origin/mr/%d/head", mrNumber)
	targetRef := "origin/master"
	asyncDiff := gitClient.AsyncDiff(traceID, repoDir, targetRef, mrRef)
	fmt.Printf("  ✅ AsyncCall created: ID=%s, Timeout=%v\n", asyncDiff.ID, asyncDiff.Timeout)

	start = time.Now()
	var diffResult any
	var diffErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		diffResult, diffErr = asyncDiff.Handler(ctx)
	}()
	wg.Wait()
	elapsed = time.Since(start)

	if diffErr != nil {
		fmt.Printf("  ❌ Diff failed: %v\n", diffErr)
	} else {
		diffs := diffResult.([]git.DiffResult)
		fmt.Printf("  ✅ Diff completed in %v\n", elapsed)
		fmt.Printf("     Files changed: %d\n", len(diffs))
		for i, d := range diffs {
			if i >= 5 {
				fmt.Printf("     ... and %d more\n", len(diffs)-5)
				break
			}
			fmt.Printf("     - %s [%s] +%d/-%d\n", d.FilePath, d.Status, d.Additions, d.Deletions)
		}
	}

	// ============================================
	// Test 4: Async Grep
	// ============================================
	fmt.Println("\n[Test 4] Testing Async Grep...")

	asyncGrep := gitClient.AsyncGrep(traceID, repoDir, "TODO", "HEAD", git.WithMaxMatches(10))
	fmt.Printf("  ✅ AsyncCall created: ID=%s, Timeout=%v\n", asyncGrep.ID, asyncGrep.Timeout)

	start = time.Now()
	var grepResult any
	var grepErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		grepResult, grepErr = asyncGrep.Handler(ctx)
	}()
	wg.Wait()
	elapsed = time.Since(start)

	if grepErr != nil {
		fmt.Printf("  ❌ Grep failed: %v\n", grepErr)
	} else {
		result := grepResult.(*git.GrepResult)
		fmt.Printf("  ✅ Grep completed in %v\n", elapsed)
		fmt.Printf("     Total matches: %d\n", result.Total)
		for i, m := range result.Matches {
			if i >= 5 {
				fmt.Printf("     ... and %d more\n", len(result.Matches)-5)
				break
			}
			fmt.Printf("     %s:%d: %s\n", m.FilePath, m.LineNumber, truncate(m.Content, 60))
		}
	}

	// ============================================
	// Test 5: Parallel Async Operations
	// ============================================
	fmt.Println("\n[Test 5] Testing Parallel Async Operations...")

	// Simulate running multiple async calls in parallel (like executor does)
	calls := []*executor.AsyncCall{
		gitClient.AsyncGrep(traceID, repoDir, "error", "HEAD", git.WithMaxMatches(5)),
		gitClient.AsyncGrep(traceID, repoDir, "warning", "HEAD", git.WithMaxMatches(5)),
		gitClient.AsyncGrep(traceID, repoDir, "FIXME", "HEAD", git.WithMaxMatches(5)),
	}

	fmt.Printf("  Running %d async calls in parallel...\n", len(calls))
	start = time.Now()

	results := make([]any, len(calls))
	errors := make([]error, len(calls))

	for i, call := range calls {
		wg.Add(1)
		go func(idx int, c *executor.AsyncCall) {
			defer wg.Done()
			results[idx], errors[idx] = c.Handler(ctx)
		}(i, call)
	}
	wg.Wait()
	elapsed = time.Since(start)

	fmt.Printf("  ✅ All parallel calls completed in %v\n", elapsed)
	for i, call := range calls {
		if errors[i] != nil {
			fmt.Printf("     %s: ❌ %v\n", call.ID, errors[i])
		} else if r, ok := results[i].(*git.GrepResult); ok {
			fmt.Printf("     %s: ✅ %d matches\n", call.ID, r.Total)
		}
	}

	// ============================================
	// Test 6: Result Extraction Helpers
	// ============================================
	fmt.Println("\n[Test 6] Testing Result Extraction Helpers...")

	// Simulate task.Data population (like executor does)
	taskData := make(map[string]any)
	taskData["async_clone_root_opengauss"] = cloneResult
	taskData["async_diff_"+git.SanitizeCallIDForTest(traceID)] = diffResult

	// Extract using helper functions
	extractedRepoDir, ok := git.AsyncCloneResult(taskData, repoFullName)
	if ok {
		fmt.Printf("  ✅ AsyncCloneResult extracted: %s\n", extractedRepoDir)
	} else {
		fmt.Println("  ❌ Failed to extract clone result")
	}

	extractedDiffs, ok := git.AsyncDiffResult(taskData, traceID)
	if ok {
		fmt.Printf("  ✅ AsyncDiffResult extracted: %d files\n", len(extractedDiffs))
	} else {
		fmt.Println("  ❌ Failed to extract diff result")
	}

	// ============================================
	// Cleanup
	// ============================================
	fmt.Println("\n[Test 7] Async Cleanup...")
	asyncCleanup := gitClient.AsyncCleanup(traceID)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = asyncCleanup.Handler(ctx)
	}()
	wg.Wait()
	fmt.Println("  ✅ Cleanup completed")

	fmt.Println("\n========================================")
	fmt.Println("All Async Tests Complete!")
	fmt.Println("========================================")
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}
