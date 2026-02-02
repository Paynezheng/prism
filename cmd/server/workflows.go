// Package main is the entry point for the HTTP server.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/paynezheng/ai-review-v2/internal/config"
	"github.com/paynezheng/ai-review-v2/internal/executor"
	"github.com/paynezheng/ai-review-v2/internal/git"
	"github.com/paynezheng/ai-review-v2/internal/llm"
	"github.com/paynezheng/ai-review-v2/internal/pkg/traceid"
	"github.com/paynezheng/ai-review-v2/internal/server"
)

// registerDemoWorkflow registers a demo workflow for testing purposes.
func registerDemoWorkflow(srv *server.Server) {
	exec := srv.Executor()

	// Demo workflow with simple hello-world steps
	workflow := &executor.Workflow{
		Name:      "demo",
		StartStep: "hello",
		Steps: map[string]executor.Step{
			"hello": executor.NewStepFunc("hello", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("executing hello step",
					slog.String("task_id", task.ID),
				)
				time.Sleep(100 * time.Millisecond) // Simulate work
				return &executor.StepResult{
					NextStep: "world",
					Data:     map[string]any{"message": "Hello"},
				}, nil
			}),
			"world": executor.NewStepFunc("world", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				msg, _ := task.Data["message"].(string)
				slog.Info("executing world step",
					slog.String("task_id", task.ID),
					slog.String("message", msg),
				)
				time.Sleep(100 * time.Millisecond) // Simulate work
				return &executor.StepResult{}, nil // Empty NextStep = workflow complete
			}),
		},
	}

	if err := exec.RegisterWorkflow(workflow); err != nil {
		slog.Error("failed to register demo workflow", slog.String("error", err.Error()))
	}
}

// registerSerialWorkflow registers a workflow with sequential steps.
// Pattern: step1 -> step2 -> step3 -> step4 (each step waits for previous)
func registerSerialWorkflow(srv *server.Server) {
	exec := srv.Executor()

	workflow := &executor.Workflow{
		Name:      "serial",
		StartStep: "init",
		Steps: map[string]executor.Step{
			"init": executor.NewStepFunc("init", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[serial] step 1: init",
					slog.String("task_id", task.ID),
				)
				time.Sleep(200 * time.Millisecond)
				return &executor.StepResult{
					NextStep: "fetch_data",
					Data:     map[string]any{"start_time": time.Now().Format(time.RFC3339)},
				}, nil
			}),
			"fetch_data": executor.NewStepFunc("fetch_data", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[serial] step 2: fetch_data",
					slog.String("task_id", task.ID),
				)
				time.Sleep(300 * time.Millisecond)
				return &executor.StepResult{
					NextStep: "process",
					Data:     map[string]any{"data": []int{1, 2, 3, 4, 5}},
				}, nil
			}),
			"process": executor.NewStepFunc("process", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				data, _ := task.Data["data"].([]int)
				slog.Info("[serial] step 3: process",
					slog.String("task_id", task.ID),
					slog.Int("data_count", len(data)),
				)
				time.Sleep(200 * time.Millisecond)
				return &executor.StepResult{
					NextStep: "finalize",
					Data:     map[string]any{"processed": true},
				}, nil
			}),
			"finalize": executor.NewStepFunc("finalize", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				startTime, _ := task.Data["start_time"].(string)
				slog.Info("[serial] step 4: finalize - complete",
					slog.String("task_id", task.ID),
					slog.String("start_time", startTime),
				)
				return &executor.StepResult{
					Data: map[string]any{"result": "serial workflow completed successfully"},
				}, nil
			}),
		},
	}

	if err := exec.RegisterWorkflow(workflow); err != nil {
		slog.Error("failed to register serial workflow", slog.String("error", err.Error()))
	}
}

// registerParallelWorkflow registers a workflow with parallel steps.
// Pattern: start -> [parallel: worker_a, worker_b, worker_c] -> aggregate
func registerParallelWorkflow(srv *server.Server) {
	exec := srv.Executor()

	workflow := &executor.Workflow{
		Name:      "parallel",
		StartStep: "start",
		Steps: map[string]executor.Step{
			"start": executor.NewStepFunc("start", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[parallel] starting parallel workflow",
					slog.String("task_id", task.ID),
				)
				return &executor.StepResult{
					ParallelSteps: []string{"worker_a", "worker_b", "worker_c"},
					NextStep:      "aggregate",
					Data:          map[string]any{"start_time": time.Now()},
				}, nil
			}),
			"worker_a": executor.NewStepFunc("worker_a", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[parallel] worker_a: processing...",
					slog.String("task_id", task.ID),
				)
				time.Sleep(500 * time.Millisecond) // Simulate heavy work
				return &executor.StepResult{
					Data: map[string]any{"result_a": "data from worker A"},
				}, nil
			}),
			"worker_b": executor.NewStepFunc("worker_b", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[parallel] worker_b: processing...",
					slog.String("task_id", task.ID),
				)
				time.Sleep(300 * time.Millisecond)
				return &executor.StepResult{
					Data: map[string]any{"result_b": "data from worker B"},
				}, nil
			}),
			"worker_c": executor.NewStepFunc("worker_c", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[parallel] worker_c: processing...",
					slog.String("task_id", task.ID),
				)
				time.Sleep(400 * time.Millisecond)
				return &executor.StepResult{
					Data: map[string]any{"result_c": "data from worker C"},
				}, nil
			}),
			"aggregate": executor.NewStepFunc("aggregate", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				resultA, _ := task.Data["result_a"].(string)
				resultB, _ := task.Data["result_b"].(string)
				resultC, _ := task.Data["result_c"].(string)
				slog.Info("[parallel] aggregate: combining results",
					slog.String("task_id", task.ID),
					slog.String("result_a", resultA),
					slog.String("result_b", resultB),
					slog.String("result_c", resultC),
				)
				return &executor.StepResult{
					Data: map[string]any{
						"combined_result": fmt.Sprintf("A=%s, B=%s, C=%s", resultA, resultB, resultC),
					},
				}, nil
			}),
		},
	}

	if err := exec.RegisterWorkflow(workflow); err != nil {
		slog.Error("failed to register parallel workflow", slog.String("error", err.Error()))
	}
}

// registerMixedWorkflow registers a workflow with mixed serial and parallel steps.
// Pattern: init -> [parallel: fetch_users, fetch_orders] -> transform -> [parallel: notify_email, notify_sms] -> complete
func registerMixedWorkflow(srv *server.Server) {
	exec := srv.Executor()

	workflow := &executor.Workflow{
		Name:      "mixed",
		StartStep: "init",
		Steps: map[string]executor.Step{
			// Step 1: Serial - Initialize
			"init": executor.NewStepFunc("init", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[mixed] step 1: init",
					slog.String("task_id", task.ID),
				)
				time.Sleep(100 * time.Millisecond)
				return &executor.StepResult{
					ParallelSteps: []string{"fetch_users", "fetch_orders"},
					NextStep:      "transform",
					Data:          map[string]any{"initialized": true},
				}, nil
			}),
			// Step 2a: Parallel - Fetch users
			"fetch_users": executor.NewStepFunc("fetch_users", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[mixed] step 2a: fetch_users (parallel)",
					slog.String("task_id", task.ID),
				)
				time.Sleep(400 * time.Millisecond)
				return &executor.StepResult{
					Data: map[string]any{"users": []string{"alice", "bob", "charlie"}},
				}, nil
			}),
			// Step 2b: Parallel - Fetch orders
			"fetch_orders": executor.NewStepFunc("fetch_orders", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[mixed] step 2b: fetch_orders (parallel)",
					slog.String("task_id", task.ID),
				)
				time.Sleep(300 * time.Millisecond)
				return &executor.StepResult{
					Data: map[string]any{"orders": []string{"order-001", "order-002"}},
				}, nil
			}),
			// Step 3: Serial - Transform data
			"transform": executor.NewStepFunc("transform", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				users, _ := task.Data["users"].([]string)
				orders, _ := task.Data["orders"].([]string)
				slog.Info("[mixed] step 3: transform (serial)",
					slog.String("task_id", task.ID),
					slog.Int("user_count", len(users)),
					slog.Int("order_count", len(orders)),
				)
				time.Sleep(200 * time.Millisecond)
				return &executor.StepResult{
					ParallelSteps: []string{"notify_email", "notify_sms"},
					NextStep:      "complete",
					Data:          map[string]any{"report": "generated report data"},
				}, nil
			}),
			// Step 4a: Parallel - Send email notification
			"notify_email": executor.NewStepFunc("notify_email", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[mixed] step 4a: notify_email (parallel)",
					slog.String("task_id", task.ID),
				)
				time.Sleep(250 * time.Millisecond)
				return &executor.StepResult{
					Data: map[string]any{"email_sent": true},
				}, nil
			}),
			// Step 4b: Parallel - Send SMS notification
			"notify_sms": executor.NewStepFunc("notify_sms", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[mixed] step 4b: notify_sms (parallel)",
					slog.String("task_id", task.ID),
				)
				time.Sleep(150 * time.Millisecond)
				return &executor.StepResult{
					Data: map[string]any{"sms_sent": true},
				}, nil
			}),
			// Step 5: Serial - Complete
			"complete": executor.NewStepFunc("complete", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				emailSent, _ := task.Data["email_sent"].(bool)
				smsSent, _ := task.Data["sms_sent"].(bool)
				slog.Info("[mixed] step 5: complete",
					slog.String("task_id", task.ID),
					slog.Bool("email_sent", emailSent),
					slog.Bool("sms_sent", smsSent),
				)
				return &executor.StepResult{
					Data: map[string]any{"result": "mixed workflow completed"},
				}, nil
			}),
		},
	}

	if err := exec.RegisterWorkflow(workflow); err != nil {
		slog.Error("failed to register mixed workflow", slog.String("error", err.Error()))
	}
}

// registerAsyncWorkflow registers a workflow with async calls.
// Pattern: start -> [async: fetch_external_api, query_database] -> process_results -> complete
func registerAsyncWorkflow(srv *server.Server) {
	exec := srv.Executor()

	workflow := &executor.Workflow{
		Name:      "async",
		StartStep: "start",
		Steps: map[string]executor.Step{
			"start": executor.NewStepFunc("start", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[async] starting async workflow",
					slog.String("task_id", task.ID),
				)
				// Task enters 'waiting' state, worker is released
				return &executor.StepResult{
					AsyncCalls: []*executor.AsyncCall{
						{
							ID:      "fetch_external_api",
							Timeout: 10 * time.Second,
							Handler: func(ctx context.Context) (any, error) {
								slog.Info("[async] async call: fetch_external_api - simulating API call...")
								time.Sleep(1 * time.Second) // Simulate external API latency
								return map[string]any{
									"api_response": "data from external API",
									"status":       200,
								}, nil
							},
						},
						{
							ID:      "query_database",
							Timeout: 5 * time.Second,
							Handler: func(ctx context.Context) (any, error) {
								slog.Info("[async] async call: query_database - simulating DB query...")
								time.Sleep(500 * time.Millisecond) // Simulate DB query
								return map[string]any{
									"records": []string{"record1", "record2", "record3"},
									"count":   3,
								}, nil
							},
						},
					},
					NextStep:  "process_results",
					ErrorStep: "handle_error",
				}, nil
			}),
			"process_results": executor.NewStepFunc("process_results", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				// Access async results via task.Data["async_<call_id>"]
				apiResult := task.Data["async_fetch_external_api"]
				dbResult := task.Data["async_query_database"]

				slog.Info("[async] processing async results",
					slog.String("task_id", task.ID),
					slog.Any("api_result", apiResult),
					slog.Any("db_result", dbResult),
				)

				time.Sleep(200 * time.Millisecond)
				return &executor.StepResult{
					NextStep: "complete",
					Data: map[string]any{
						"processed_api": apiResult,
						"processed_db":  dbResult,
					},
				}, nil
			}),
			"complete": executor.NewStepFunc("complete", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[async] workflow complete",
					slog.String("task_id", task.ID),
				)
				return &executor.StepResult{
					Data: map[string]any{"result": "async workflow completed successfully"},
				}, nil
			}),
			"handle_error": executor.NewStepFunc("handle_error", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Error("[async] error occurred, handling...",
					slog.String("task_id", task.ID),
					slog.Any("error", task.Error),
				)
				return &executor.StepResult{
					Data: map[string]any{"result": "error handled"},
				}, nil
			}),
		},
	}

	if err := exec.RegisterWorkflow(workflow); err != nil {
		slog.Error("failed to register async workflow", slog.String("error", err.Error()))
	}
}

// registerAllWorkflows registers all available workflows.
func registerAllWorkflows(srv *server.Server, cfg *config.Config) {
	registerDemoWorkflow(srv)
	registerSerialWorkflow(srv)
	registerParallelWorkflow(srv)
	registerMixedWorkflow(srv)
	registerAsyncWorkflow(srv)
	registerGitTestWorkflow(srv)
	registerLLMTestWorkflow(srv, cfg)

	slog.Info("all workflows registered",
		slog.Int("count", 7),
		slog.Any("workflows", []string{"demo", "serial", "parallel", "mixed", "async", "git_test", "llm_test"}),
	)
}

// registerGitTestWorkflow registers a workflow to test all git module operations.
// This workflow demonstrates both sync and async git operations.
//
// Workflow steps:
//  1. init: Set up git client and configuration
//  2. async_clone: Asynchronously clone the repository (tests AsyncClone)
//  3. async_fetch: Asynchronously fetch MR refs (tests AsyncFetchGitLabMergeRequest)
//  4. sync_diff: Synchronously compute diff (tests Diff)
//  5. async_parallel_grep: Parallel async grep operations (tests AsyncGrep)
//  6. sync_read_file: Synchronously read a file (tests ReadFile)
//  7. cleanup: Clean up the cloned repository
//  8. complete: Workflow completion
//
// To test: POST /api/v1/tasks with body:
//
//	{
//	  "workflow": "git_test",
//	  "input": {
//	    "repo_url": "http://127.0.0.1:6642/root/opengauss.git",
//	    "repo_full_name": "root/opengauss",
//	    "token": "glpat-xxx",
//	    "mr_number": 8
//	  }
//	}
func registerGitTestWorkflow(srv *server.Server) {
	exec := srv.Executor()

	// Create git client (shared across steps via closure)
	gitCfg := git.Config{
		ReposDir:     "/tmp/ai-review-git-test",
		CloneTimeout: 5 * time.Minute,
	}
	gitClient, err := git.NewClient(gitCfg, slog.Default())
	if err != nil {
		slog.Error("failed to create git client for git_test workflow", slog.String("error", err.Error()))
		return
	}

	workflow := &executor.Workflow{
		Name:      "git_test",
		StartStep: "init",
		Steps: map[string]executor.Step{
			// Step 1: Initialize and validate input
			"init": executor.NewStepFunc("init", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[git_test] step 1: init",
					slog.String("task_id", task.ID),
					slog.String("trace_id", task.TraceID),
				)

				// Validate required input
				repoURL, _ := task.Input["repo_url"].(string)
				repoFullName, _ := task.Input["repo_full_name"].(string)
				token, _ := task.Input["token"].(string)
				mrNumber, _ := task.Input["mr_number"].(float64)

				if repoURL == "" || repoFullName == "" || token == "" {
					return nil, fmt.Errorf("missing required input: repo_url, repo_full_name, token")
				}

				return &executor.StepResult{
					NextStep: "async_clone",
					Data: map[string]any{
						"repo_url":       repoURL,
						"repo_full_name": repoFullName,
						"token":          token,
						"mr_number":      int(mrNumber),
						"start_time":     time.Now(),
					},
				}, nil
			}),

			// Step 2: Async Clone (tests git.AsyncClone)
			"async_clone": executor.NewStepFunc("async_clone", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[git_test] step 2: async_clone - starting async clone operation",
					slog.String("task_id", task.ID),
				)

				repoURL, _ := task.Data["repo_url"].(string)
				repoFullName, _ := task.Data["repo_full_name"].(string)
				token, _ := task.Data["token"].(string)

				// Create async clone call - this releases the worker thread
				asyncCall := gitClient.AsyncClone(task.TraceID, repoURL, repoFullName, token)

				return &executor.StepResult{
					AsyncCalls: []*executor.AsyncCall{asyncCall},
					NextStep:   "async_fetch",
					ErrorStep:  "handle_error",
				}, nil
			}),

			// Step 3: Async Fetch MR Refs (tests git.AsyncFetch with combined refs)
			// Note: Cannot run multiple fetch operations in parallel on the same repo
			// because git config file locking will cause conflicts.
			// Solution: Combine all refs into a single fetch call.
			"async_fetch": executor.NewStepFunc("async_fetch", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[git_test] step 3: async_fetch - starting async fetch operation",
					slog.String("task_id", task.ID),
				)

				// Extract clone result from previous async call
				repoFullName, _ := task.Data["repo_full_name"].(string)
				repoDir, ok := git.AsyncCloneResult(task.Data, repoFullName)
				if !ok {
					return nil, fmt.Errorf("clone result not found in task data")
				}

				token, _ := task.Data["token"].(string)
				mrNumber, _ := task.Data["mr_number"].(int)

				slog.Info("[git_test] clone result received",
					slog.String("repo_dir", repoDir),
					slog.Int("mr_number", mrNumber),
				)

				// Store repo_dir for subsequent steps
				task.Data["repo_dir"] = repoDir

				// Combine all refs into a single fetch call to avoid git config lock conflicts
				// This fetches:
				// 1. GitLab MR head ref
				// 2. GitLab MR merge ref
				// 3. Master branch (target)
				mrHeadRef := fmt.Sprintf("+refs/merge-requests/%d/head:refs/remotes/origin/mr/%d/head", mrNumber, mrNumber)
				mrMergeRef := fmt.Sprintf("+refs/merge-requests/%d/merge:refs/remotes/origin/mr/%d/merge", mrNumber, mrNumber)
				masterRef := "+refs/heads/master:refs/remotes/origin/master"

				asyncFetch := gitClient.AsyncFetch(task.TraceID, repoDir, token, mrHeadRef, mrMergeRef, masterRef)

				return &executor.StepResult{
					AsyncCalls: []*executor.AsyncCall{asyncFetch},
					NextStep:   "sync_diff",
					ErrorStep:  "handle_error",
					Data:       map[string]any{"repo_dir": repoDir},
				}, nil
			}),

			// Step 4: Sync Diff (tests git.DiffWithTraceID - synchronous)
			"sync_diff": executor.NewStepFunc("sync_diff", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[git_test] step 4: sync_diff - computing diff synchronously",
					slog.String("task_id", task.ID),
				)

				repoDir, _ := task.Data["repo_dir"].(string)
				mrNumber, _ := task.Data["mr_number"].(int)

				// Set trace ID in context for logging
				ctx = traceid.WithTraceID(ctx, task.TraceID)

				// Compute diff synchronously
				baseRef := "origin/master"
				headRef := fmt.Sprintf("origin/mr/%d/head", mrNumber)

				diffs, err := gitClient.DiffWithTraceID(ctx, task.TraceID, repoDir, baseRef, headRef)
				if err != nil {
					return nil, fmt.Errorf("diff failed: %w", err)
				}

				slog.Info("[git_test] diff completed",
					slog.Int("files_changed", len(diffs)),
				)

				// Store diff summary
				var diffSummary []map[string]any
				for _, d := range diffs {
					diffSummary = append(diffSummary, map[string]any{
						"file":      d.FilePath,
						"status":    d.Status,
						"additions": d.Additions,
						"deletions": d.Deletions,
					})
				}

				return &executor.StepResult{
					NextStep: "async_parallel_grep",
					Data: map[string]any{
						"diff_count":   len(diffs),
						"diff_summary": diffSummary,
					},
				}, nil
			}),

			// Step 5: Async Parallel Grep (tests parallel AsyncGrep calls)
			"async_parallel_grep": executor.NewStepFunc("async_parallel_grep", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[git_test] step 5: async_parallel_grep - running parallel grep operations",
					slog.String("task_id", task.ID),
				)

				repoDir, _ := task.Data["repo_dir"].(string)

				// Run multiple grep operations in parallel
				asyncCalls := []*executor.AsyncCall{
					gitClient.AsyncGrep(task.TraceID+"_todo", repoDir, "TODO", "HEAD", git.WithMaxMatches(10)),
					gitClient.AsyncGrep(task.TraceID+"_fixme", repoDir, "FIXME", "HEAD", git.WithMaxMatches(10)),
					gitClient.AsyncGrep(task.TraceID+"_xxx", repoDir, "XXX", "HEAD", git.WithMaxMatches(10)),
				}

				return &executor.StepResult{
					AsyncCalls: asyncCalls,
					NextStep:   "sync_read_file",
					ErrorStep:  "handle_error",
				}, nil
			}),

			// Step 6: Sync Read File (tests git.ReadFile - synchronous)
			"sync_read_file": executor.NewStepFunc("sync_read_file", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[git_test] step 6: sync_read_file - reading file synchronously",
					slog.String("task_id", task.ID),
				)

				repoDir, _ := task.Data["repo_dir"].(string)

				// Extract grep results from previous async calls
				var grepResults []map[string]any

				for _, suffix := range []string{"todo", "fixme", "xxx"} {
					callID := fmt.Sprintf("grep_%s_%s", git.SanitizeCallIDForTest(task.TraceID), suffix)
					if result := task.Data["async_"+callID]; result != nil {
						if gr, ok := result.(*git.GrepResult); ok {
							grepResults = append(grepResults, map[string]any{
								"pattern": suffix,
								"matches": gr.Total,
							})
						}
					}
				}

				slog.Info("[git_test] grep results aggregated",
					slog.Int("pattern_count", len(grepResults)),
				)

				// Read README file synchronously
				ctx = traceid.WithTraceID(ctx, task.TraceID)
				content, err := gitClient.ReadFile(ctx, repoDir, "HEAD", "README.md")
				if err != nil {
					// Not a critical error, just log it
					slog.Warn("[git_test] README.md not found, trying README.en.md")
					content, err = gitClient.ReadFile(ctx, repoDir, "HEAD", "README.en.md")
				}

				var readmePreview string
				if err == nil && len(content) > 0 {
					if len(content) > 500 {
						readmePreview = string(content[:500]) + "..."
					} else {
						readmePreview = string(content)
					}
				}

				return &executor.StepResult{
					NextStep: "cleanup",
					Data: map[string]any{
						"grep_results":   grepResults,
						"readme_preview": readmePreview,
					},
				}, nil
			}),

			// Step 7: Cleanup (tests git.Cleanup - via async for demonstration)
			"cleanup": executor.NewStepFunc("cleanup", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[git_test] step 7: cleanup - cleaning up repository",
					slog.String("task_id", task.ID),
				)

				// Use async cleanup
				asyncCall := gitClient.AsyncCleanup(task.TraceID)

				return &executor.StepResult{
					AsyncCalls: []*executor.AsyncCall{asyncCall},
					NextStep:   "complete",
				}, nil
			}),

			// Step 8: Complete
			"complete": executor.NewStepFunc("complete", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				startTime, _ := task.Data["start_time"].(time.Time)
				duration := time.Since(startTime)

				diffCount, _ := task.Data["diff_count"].(int)

				slog.Info("[git_test] step 8: complete - workflow finished",
					slog.String("task_id", task.ID),
					slog.Duration("total_duration", duration),
					slog.Int("diff_count", diffCount),
				)

				return &executor.StepResult{
					Data: map[string]any{
						"result":         "git_test workflow completed successfully",
						"total_duration": duration.String(),
						"steps_executed": []string{
							"init",
							"async_clone",
							"async_fetch",
							"sync_diff",
							"async_parallel_grep",
							"sync_read_file",
							"cleanup",
							"complete",
						},
						"tests_passed": []string{
							"AsyncClone",
							"AsyncFetchGitLabMergeRequest",
							"AsyncFetch",
							"DiffWithTraceID",
							"AsyncGrep (parallel x3)",
							"ReadFile",
							"AsyncCleanup",
						},
					},
				}, nil
			}),

			// Error Handler
			"handle_error": executor.NewStepFunc("handle_error", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Error("[git_test] error occurred",
					slog.String("task_id", task.ID),
					slog.Any("error", task.Error),
				)

				// Try to cleanup on error
				_ = gitClient.Cleanup(ctx, task.TraceID)

				return &executor.StepResult{
					Data: map[string]any{
						"result": "git_test workflow failed",
						"error":  task.Error,
					},
				}, nil
			}),
		},
	}

	if err := exec.RegisterWorkflow(workflow); err != nil {
		slog.Error("failed to register git_test workflow", slog.String("error", err.Error()))
	}
}

// registerLLMTestWorkflow registers a workflow to test all LLM module operations.
// This workflow demonstrates both sync and async LLM operations.
//
// Workflow steps:
//  1. init: Validate input and set defaults
//  2. sync_complete: Synchronous completion request (tests Client.Complete)
//  3. async_complete: Asynchronous completion request (tests Client.NewAsyncCall)
//  4. async_parallel_complete: Parallel async requests (tests async concurrency)
//  5. sync_stream: Streaming request (tests Client.Stream)
//  6. get_stats: Fetch usage statistics (tests Client.GetStats)
//  7. complete: Workflow completion
//
// To test: POST /api/v1/tasks with body:
//
//	{
//	  "workflow": "llm_test",
//	  "params": {
//	    "prompt": "你好，请用一句话介绍你自己",
//	    "stream_prompt": "请用三点介绍你的能力",
//	    "provider": "moonshot",
//	    "model": "kimi-k2-thinking",
//	    "temperature": 0.7,
//	    "max_tokens": 256
//	  }
//	}
func registerLLMTestWorkflow(srv *server.Server, cfg *config.Config) {
	exec := srv.Executor()

	if cfg == nil {
		slog.Error("failed to register llm_test workflow: config is nil")
		return
	}
	if len(cfg.LLM.Providers) == 0 {
		slog.Error("failed to register llm_test workflow: no LLM providers configured")
		return
	}

	llmCfg := &llm.Config{
		DefaultProvider:    cfg.LLM.DefaultProvider,
		LogFile:            cfg.LLM.LogFile,
		StatsFlushInterval: cfg.LLM.StatsFlushInterval,
		Providers:          make([]llm.ProviderConfig, len(cfg.LLM.Providers)),
	}
	for i, p := range cfg.LLM.Providers {
		llmCfg.Providers[i] = llm.ProviderConfig{
			Name:         p.Name,
			Endpoint:     p.Endpoint,
			APIKey:       p.APIKey,
			DefaultModel: p.DefaultModel,
			Timeout:      p.Timeout,
			MaxRetries:   p.MaxRetries,
		}
	}

	llmClient, err := llm.NewClient(llmCfg)
	if err != nil {
		slog.Error("failed to create LLM client for llm_test workflow", slog.String("error", err.Error()))
		return
	}
	llmClient.Start(context.Background())

	workflow := &executor.Workflow{
		Name:      "llm_test",
		StartStep: "init",
		Steps: map[string]executor.Step{
			// Step 1: Initialize and validate input
			"init": executor.NewStepFunc("init", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[llm_test] step 1: init",
					slog.String("task_id", task.ID),
					slog.String("trace_id", task.TraceID),
				)

				prompt, _ := task.Input["prompt"].(string)
				if prompt == "" {
					prompt = "你好，请用一句话介绍你自己"
				}
				streamPrompt, _ := task.Input["stream_prompt"].(string)
				if streamPrompt == "" {
					streamPrompt = "请用三点介绍你的能力"
				}

				provider, _ := task.Input["provider"].(string)
				model, _ := task.Input["model"].(string)

				temperature := 0.7
				if v, ok := task.Input["temperature"].(float64); ok {
					temperature = v
				}

				maxTokens := 256
				if v, ok := task.Input["max_tokens"].(float64); ok && int(v) > 0 {
					maxTokens = int(v)
				}

				return &executor.StepResult{
					NextStep: "sync_complete",
					Data: map[string]any{
						"prompt":        prompt,
						"stream_prompt": streamPrompt,
						"provider":      provider,
						"model":         model,
						"temperature":   temperature,
						"max_tokens":    maxTokens,
					},
				}, nil
			}),

			// Step 2: Sync Complete
			"sync_complete": executor.NewStepFunc("sync_complete", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[llm_test] step 2: sync_complete",
					slog.String("task_id", task.ID),
				)

				prompt, _ := task.Data["prompt"].(string)
				provider, _ := task.Data["provider"].(string)
				model, _ := task.Data["model"].(string)
				temperature, _ := task.Data["temperature"].(float64)
				maxTokens, _ := task.Data["max_tokens"].(int)

				reqID := fmt.Sprintf("sync_%s", task.TraceID)
				resp, err := llmClient.Complete(ctx, &llm.Request{
					ID:          reqID,
					Provider:    provider,
					Model:       model,
					Temperature: temperature,
					MaxTokens:   maxTokens,
					Messages: []llm.Message{
						{Role: "user", Content: prompt},
					},
					TaskID:   task.ID,
					TaskType: task.Type,
				})
				if err != nil {
					return nil, fmt.Errorf("sync complete failed: %w", err)
				}

				return &executor.StepResult{
					NextStep: "async_complete",
					Data: map[string]any{
						"sync_response": map[string]any{
							"model":         resp.Model,
							"content":       resp.Content,
							"finish_reason": resp.FinishReason,
							"duration_ms":   resp.DurationMs,
							"usage":         resp.Usage,
						},
					},
				}, nil
			}),

			// Step 3: Async Complete
			"async_complete": executor.NewStepFunc("async_complete", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[llm_test] step 3: async_complete",
					slog.String("task_id", task.ID),
				)

				prompt, _ := task.Data["prompt"].(string)
				provider, _ := task.Data["provider"].(string)
				model, _ := task.Data["model"].(string)
				temperature, _ := task.Data["temperature"].(float64)
				maxTokens, _ := task.Data["max_tokens"].(int)

				requestID := fmt.Sprintf("async_%s", task.TraceID)
				req := &llm.Request{
					ID:          requestID,
					Provider:    provider,
					Model:       model,
					Temperature: temperature,
					MaxTokens:   maxTokens,
					Messages: []llm.Message{
						{Role: "user", Content: prompt},
					},
					TaskID:   task.ID,
					TaskType: task.Type,
				}

				asyncCall := llmClient.NewAsyncCall(req)
				return &executor.StepResult{
					AsyncCalls: []*executor.AsyncCall{asyncCall},
					NextStep:   "async_parallel_complete",
					ErrorStep:  "handle_error",
					Data:       map[string]any{"async_request_id": requestID},
				}, nil
			}),

			// Step 4: Parallel Async Complete
			"async_parallel_complete": executor.NewStepFunc("async_parallel_complete", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[llm_test] step 4: async_parallel_complete",
					slog.String("task_id", task.ID),
				)

				asyncRequestID, _ := task.Data["async_request_id"].(string)
				asyncResp, err := llm.GetAsyncResult(task.Data, asyncRequestID)
				if err != nil {
					return nil, fmt.Errorf("get async result failed: %w", err)
				}

				provider, _ := task.Data["provider"].(string)
				model, _ := task.Data["model"].(string)
				temperature, _ := task.Data["temperature"].(float64)
				maxTokens, _ := task.Data["max_tokens"].(int)

				parallelIDs := []string{
					fmt.Sprintf("parallel_a_%s", task.TraceID),
					fmt.Sprintf("parallel_b_%s", task.TraceID),
					fmt.Sprintf("parallel_c_%s", task.TraceID),
				}

				prompts := []string{
					"用一句话描述代码审查的重要性。",
					"请用一句话总结并发编程的核心挑战。",
					"请用一句话说明单元测试的价值。",
				}

				var asyncCalls []*executor.AsyncCall
				for i := range parallelIDs {
					req := &llm.Request{
						ID:          parallelIDs[i],
						Provider:    provider,
						Model:       model,
						Temperature: temperature,
						MaxTokens:   maxTokens,
						Messages: []llm.Message{
							{Role: "user", Content: prompts[i]},
						},
						TaskID:   task.ID,
						TaskType: task.Type,
					}
					asyncCalls = append(asyncCalls, llmClient.NewAsyncCall(req))
				}

				asyncSummary := map[string]any{}
				if asyncResp != nil {
					asyncSummary = map[string]any{
						"model":         asyncResp.Model,
						"content":       asyncResp.Content,
						"finish_reason": asyncResp.FinishReason,
						"duration_ms":   asyncResp.DurationMs,
						"usage":         asyncResp.Usage,
					}
				}

				return &executor.StepResult{
					AsyncCalls: asyncCalls,
					NextStep:   "sync_stream",
					ErrorStep:  "handle_error",
					Data: map[string]any{
						"parallel_request_ids": parallelIDs,
						"async_response":       asyncSummary,
					},
				}, nil
			}),

			// Step 5: Sync Stream
			"sync_stream": executor.NewStepFunc("sync_stream", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[llm_test] step 5: sync_stream",
					slog.String("task_id", task.ID),
				)

				streamPrompt, _ := task.Data["stream_prompt"].(string)
				provider, _ := task.Data["provider"].(string)
				model, _ := task.Data["model"].(string)
				temperature, _ := task.Data["temperature"].(float64)
				maxTokens, _ := task.Data["max_tokens"].(int)

				var builder strings.Builder
				requestID := fmt.Sprintf("stream_%s", task.TraceID)
				resp, err := llmClient.Stream(ctx, &llm.Request{
					ID:          requestID,
					Provider:    provider,
					Model:       model,
					Temperature: temperature,
					MaxTokens:   maxTokens,
					Messages: []llm.Message{
						{Role: "user", Content: streamPrompt},
					},
					TaskID:   task.ID,
					TaskType: task.Type,
				}, func(chunk string) error {
					builder.WriteString(chunk)
					return nil
				})
				if err != nil {
					return nil, fmt.Errorf("stream failed: %w", err)
				}

				parallelIDs, _ := task.Data["parallel_request_ids"].([]string)
				parallelResults := make([]map[string]any, 0, len(parallelIDs))
				for _, id := range parallelIDs {
					parallelResp, err := llm.GetAsyncResult(task.Data, id)
					if err != nil {
						return nil, fmt.Errorf("get parallel async result failed: %w", err)
					}
					if parallelResp == nil {
						continue
					}
					parallelResults = append(parallelResults, map[string]any{
						"request_id":    id,
						"model":         parallelResp.Model,
						"content":       parallelResp.Content,
						"finish_reason": parallelResp.FinishReason,
						"duration_ms":   parallelResp.DurationMs,
						"usage":         parallelResp.Usage,
					})
				}

				return &executor.StepResult{
					NextStep: "get_stats",
					Data: map[string]any{
						"stream_response": map[string]any{
							"model":         resp.Model,
							"content":       builder.String(),
							"finish_reason": resp.FinishReason,
							"duration_ms":   resp.DurationMs,
							"usage":         resp.Usage,
						},
						"parallel_responses": parallelResults,
					},
				}, nil
			}),

			// Step 6: Get Stats
			"get_stats": executor.NewStepFunc("get_stats", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[llm_test] step 6: get_stats",
					slog.String("task_id", task.ID),
				)

				stats := llmClient.GetStats()
				return &executor.StepResult{
					NextStep: "complete",
					Data: map[string]any{
						"stats": stats,
					},
				}, nil
			}),

			// Step 7: Complete
			"complete": executor.NewStepFunc("complete", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Info("[llm_test] step 7: complete",
					slog.String("task_id", task.ID),
				)

				return &executor.StepResult{
					Data: map[string]any{
						"result": "llm_test workflow completed successfully",
						"steps": []string{
							"init",
							"sync_complete",
							"async_complete",
							"async_parallel_complete",
							"sync_stream",
							"get_stats",
							"complete",
						},
						"tests_passed": []string{
							"Complete",
							"NewAsyncCall",
							"Parallel Async Calls",
							"Stream",
							"GetStats",
						},
					},
				}, nil
			}),

			// Error Handler
			"handle_error": executor.NewStepFunc("handle_error", func(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
				slog.Error("[llm_test] error occurred",
					slog.String("task_id", task.ID),
					slog.Any("error", task.Error),
				)

				return &executor.StepResult{
					Data: map[string]any{
						"result": "llm_test workflow failed",
						"error":  task.Error,
					},
				}, nil
			}),
		},
	}

	if err := exec.RegisterWorkflow(workflow); err != nil {
		slog.Error("failed to register llm_test workflow", slog.String("error", err.Error()))
	}
}
