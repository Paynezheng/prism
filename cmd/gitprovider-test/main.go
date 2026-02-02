package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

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

	// GitLab configuration from config.yaml.template
	gitlabCfg := gitprovider.Config{
		Name:          "gitlab",
		BaseURL:       "http://127.0.0.1:6642",
		RepoToken:     "glpat-gg1XxZU9zhQWLxhZbr1l4286MQp1OjEH.01.0w1tibtx7",
		APIToken:      "glpat-d16LY7UNr54RwdBrcFcv7m86MQp1OjMH.01.0w1hf220v",
		WebhookSecret: "",
		Timeout:       30 * time.Second,
	}

	fmt.Println("========================================")
	fmt.Println("Testing GitLab Provider Implementation")
	fmt.Println("========================================")

	// Test 1: Create GitLab Provider
	fmt.Println("\n[Test 1] Creating GitLab Provider...")
	provider, err := gitprovider.NewGitLabProvider(gitlabCfg, logger)
	if err != nil {
		fmt.Printf("❌ Failed to create provider: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✅ Provider created: %s\n", provider.Name())

	// Project ID 4, MR !8
	projectID := "4"
	mrNumber := 8

	// Test 2: Get Merge Request
	fmt.Printf("\n[Test 2] Getting MR !%d from project %s...\n", mrNumber, projectID)
	mr, err := provider.GetMergeRequest(ctx, projectID, mrNumber)
	if err != nil {
		fmt.Printf("❌ Failed to get MR: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✅ MR Retrieved:\n")
	fmt.Printf("   - Number: %d\n", mr.MRNumber)
	fmt.Printf("   - Title: %s\n", mr.Title)
	fmt.Printf("   - Author: %s\n", mr.Author)
	fmt.Printf("   - State: %s\n", mr.State)
	fmt.Printf("   - Source: %s -> Target: %s\n", mr.SourceBranch, mr.TargetBranch)
	fmt.Printf("   - HeadSHA: %s\n", mr.HeadSHA)
	fmt.Printf("   - URL: %s\n", mr.WebURL)

	// Test 3: Get MR Changes
	fmt.Printf("\n[Test 3] Getting MR changes...\n")
	files, err := provider.GetMergeRequestChanges(ctx, projectID, mrNumber)
	if err != nil {
		fmt.Printf("❌ Failed to get MR changes: %v\n", err)
	} else {
		fmt.Printf("✅ Changed files (%d):\n", len(files))
		for i, f := range files {
			fmt.Printf("   %d. %s\n", i+1, f)
		}
	}

	// Test 4: Get Repository
	fmt.Printf("\n[Test 4] Getting repository info for '%s'...\n", mr.RepoFullName)
	repo, err := provider.GetRepository(ctx, mr.RepoFullName)
	if err != nil {
		fmt.Printf("❌ Failed to get repository: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✅ Repository:\n")
	fmt.Printf("   - FullName: %s\n", repo.FullName)
	fmt.Printf("   - CloneURL: %s\n", repo.CloneURL)
	fmt.Printf("   - DefaultBranch: %s\n", repo.DefaultBranch)

	// Fix CloneURL to use configured base_url (GitLab may return external IP)
	cloneURL := fmt.Sprintf("%s/%s.git", gitlabCfg.BaseURL, repo.FullName)
	fmt.Printf("   - Using CloneURL: %s\n", cloneURL)

	// Test 5: Git Clone
	fmt.Printf("\n[Test 5] Testing git clone...\n")
	gitCfg := git.Config{
		ReposDir:     "/tmp/ai-review-test",
		CloneTimeout: 2 * time.Minute,
	}
	gitClient, err := git.NewClient(gitCfg, logger)
	if err != nil {
		fmt.Printf("❌ Failed to create git client: %v\n", err)
		os.Exit(1)
	}

	traceID := fmt.Sprintf("test-%d", time.Now().Unix())
	repoDir, err := gitClient.Clone(ctx, traceID, cloneURL, repo.FullName, gitlabCfg.RepoToken)
	if err != nil {
		fmt.Printf("❌ Failed to clone: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("✅ Cloned to: %s\n", repoDir)

	// Test 6: Fetch MR refs using GitLab-specific refs
	fmt.Printf("\n[Test 6] Fetching GitLab MR refs (refs/merge-requests/%d/head)...\n", mrNumber)
	err = gitClient.FetchGitLabMergeRequest(ctx, repoDir, gitlabCfg.RepoToken, mrNumber)
	if err != nil {
		fmt.Printf("❌ Failed to fetch GitLab MR refs: %v\n", err)
	} else {
		fmt.Printf("✅ Fetched GitLab MR refs successfully\n")
	}

	// Also fetch target branch
	fmt.Printf("   Fetching target branch (%s)...\n", mr.TargetBranch)
	err = gitClient.Fetch(ctx, repoDir, gitlabCfg.RepoToken,
		fmt.Sprintf("+refs/heads/%s:refs/remotes/origin/%s", mr.TargetBranch, mr.TargetBranch))
	if err != nil {
		fmt.Printf("❌ Failed to fetch target branch: %v\n", err)
	} else {
		fmt.Printf("✅ Fetched target branch successfully\n")
	}

	// Test 7: Git Diff
	mrRef := fmt.Sprintf("origin/mr/%d/head", mrNumber)
	targetRef := fmt.Sprintf("origin/%s", mr.TargetBranch)
	fmt.Printf("\n[Test 7] Computing diff (%s vs %s)...\n", targetRef, mrRef)
	diffs, err := gitClient.Diff(ctx, repoDir, targetRef, mrRef)
	if err != nil {
		fmt.Printf("❌ Failed to diff: %v\n", err)
	} else {
		fmt.Printf("✅ Diff results (%d files):\n", len(diffs))
		for _, d := range diffs {
			fmt.Printf("   - %s [%s] +%d/-%d\n", d.FilePath, d.Status, d.Additions, d.Deletions)
			if len(d.Patch) > 0 && len(d.Patch) < 500 {
				fmt.Printf("     Patch preview:\n%s\n", d.Patch)
			}
		}
	}

	// Test 8: Git Grep
	fmt.Printf("\n[Test 8] Searching for 'func' in code...\n")
	grepResult, err := gitClient.Grep(ctx, repoDir, "func", "HEAD", git.WithMaxMatches(5))
	if err != nil {
		fmt.Printf("❌ Failed to grep: %v\n", err)
	} else {
		fmt.Printf("✅ Grep results (%d matches):\n", grepResult.Total)
		for i, m := range grepResult.Matches {
			if i >= 5 {
				fmt.Printf("   ... and %d more\n", grepResult.Total-5)
				break
			}
			fmt.Printf("   %s:%d: %s\n", m.FilePath, m.LineNumber, m.Content)
		}
	}

	// Cleanup
	fmt.Printf("\n[Test 9] Cleanup...\n")
	err = gitClient.Cleanup(ctx, traceID)
	if err != nil {
		fmt.Printf("❌ Failed to cleanup: %v\n", err)
	} else {
		fmt.Printf("✅ Cleaned up\n")
	}

	fmt.Println("\n========================================")
	fmt.Println("All Tests Complete!")
	fmt.Println("========================================")
}
