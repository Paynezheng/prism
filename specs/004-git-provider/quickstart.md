# Quickstart: 004-git-provider

This guide shows how to configure Git providers, receive a webhook, and verify parsing.

## 1. Configure environment variables

Set tokens and webhook secrets in the environment (never in plain config files):

- `GITLAB_REPO_TOKEN`
- `GITLAB_API_TOKEN`
- `GITLAB_WEBHOOK_SECRET`
- `GITHUB_REPO_TOKEN`
- `GITHUB_API_TOKEN`
- `GITHUB_WEBHOOK_SECRET`

## 2. Update config.yaml

Extend your configuration with Git provider settings:

```yaml
git:
  repos_dir: ".ai-review-data/repos"
  clone_timeout: 5m
  cleanup:
    enabled: true
    max_age: 2h

gitlab:
  base_url: "https://gitlab.example.com"
  repo_token: "${GITLAB_REPO_TOKEN}"
  api_token: "${GITLAB_API_TOKEN}"
  webhook_secret: "${GITLAB_WEBHOOK_SECRET}"

github:
  base_url: "https://api.github.com"
  repo_token: "${GITHUB_REPO_TOKEN}"
  api_token: "${GITHUB_API_TOKEN}"
  webhook_secret: "${GITHUB_WEBHOOK_SECRET}"
```

## 3. Start the server

Start the service with your standard run process (for example via `go run` or your existing scripts).

## 4. Send a GitLab webhook (sample)

```bash
curl -X POST "http://localhost:16642/webhook" \
  -H "Content-Type: application/json" \
  -H "X-Gitlab-Token: ${GITLAB_WEBHOOK_SECRET}" \
  -d '{
    "object_kind": "merge_request",
    "event_type": "merge_request",
    "project": {
      "id": 123,
      "name": "demo",
      "web_url": "https://gitlab.example.com/demo",
      "git_http_url": "https://gitlab.example.com/demo.git"
    },
    "object_attributes": {
      "iid": 42,
      "title": "Add feature",
      "source_branch": "feature",
      "target_branch": "main",
      "state": "opened",
      "action": "open"
    }
  }'
```

Expected result: HTTP 200 with `{ "status": "ok" }`.

## 5. Validate GitHub webhook signature (sample)

GitHub requires a signature in `X-Hub-Signature-256`. Use HMAC-SHA256 on the raw JSON body.

```bash
# Calculate signature for GitHub webhook
PAYLOAD='{"action":"opened","number":1,"pull_request":{"number":1,"title":"Test PR","state":"open","head":{"ref":"feature","sha":"abc123"},"base":{"ref":"main"},"user":{"login":"dev"}},"repository":{"id":456,"full_name":"org/repo","clone_url":"https://github.com/org/repo.git","html_url":"https://github.com/org/repo"}}'
SIGNATURE=$(echo -n "$PAYLOAD" | openssl dgst -sha256 -hmac "${GITHUB_WEBHOOK_SECRET}" | cut -d' ' -f2)

curl -X POST "http://localhost:16642/webhook" \
  -H "Content-Type: application/json" \
  -H "X-GitHub-Event: pull_request" \
  -H "X-Hub-Signature-256: sha256=$SIGNATURE" \
  -d "$PAYLOAD"
```

## 6. Code Examples

### Creating a GitLab Provider

```go
import (
    "log/slog"
    "github.com/paynezheng/ai-review-v2/internal/gitprovider"
)

cfg := gitprovider.Config{
    Name:          "gitlab",
    BaseURL:       "https://gitlab.example.com",
    RepoToken:     os.Getenv("GITLAB_REPO_TOKEN"),
    APIToken:      os.Getenv("GITLAB_API_TOKEN"),
    WebhookSecret: os.Getenv("GITLAB_WEBHOOK_SECRET"),
    Timeout:       30 * time.Second,
}

provider, err := gitprovider.NewGitLabProvider(cfg, slog.Default())
if err != nil {
    log.Fatal(err)
}

// Get MR details
mr, err := provider.GetMergeRequest(ctx, "group/project", 42)

// Create a comment
comment, err := provider.CreateComment(ctx, gitprovider.CreateCommentRequest{
    RepoFullName: "group/project",
    MRNumber:     42,
    Body:         "This is an automated review comment.",
})
```

### Using the Git Client

```go
import (
    "log/slog"
    "github.com/paynezheng/ai-review-v2/internal/git"
)

cfg := git.Config{
    ReposDir:     "/tmp/ai-review-repos",
    CloneTimeout: 5 * time.Minute,
}

client, err := git.NewClient(cfg, slog.Default())
if err != nil {
    log.Fatal(err)
}

// Clone repository
repoDir, err := client.Clone(ctx, "trace-123", 
    "https://gitlab.example.com/group/project.git", 
    "group/project", 
    os.Getenv("GITLAB_REPO_TOKEN"))

// Get diff between commits
diffs, err := client.Diff(ctx, repoDir, "main", "feature-branch")
for _, d := range diffs {
    fmt.Printf("File: %s, Status: %s, +%d/-%d\n", 
        d.FilePath, d.Status, d.Additions, d.Deletions)
}

// Search for patterns
result, err := client.Grep(ctx, repoDir, "TODO", "HEAD", 
    git.WithIgnoreCase(), 
    git.WithMaxMatches(50))

// Cleanup when done
client.Cleanup(ctx, "trace-123")
```

### Parsing Webhooks

```go
import (
    "github.com/paynezheng/ai-review-v2/internal/webhook"
)

cfg := webhook.Config{
    GitLabSecret: os.Getenv("GITLAB_WEBHOOK_SECRET"),
    GitHubSecret: os.Getenv("GITHUB_WEBHOOK_SECRET"),
}

parser := webhook.NewParser(cfg)

// In your HTTP handler
func handleWebhook(w http.ResponseWriter, r *http.Request) {
    event, err := parser.Parse(r)
    if err != nil {
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }

    if event.ShouldTriggerReview() {
        // Queue a review task
        fmt.Printf("Triggering review for MR #%d in %s\n", 
            event.MergeRequest.MRNumber, 
            event.Repository.FullName)
    }
}
```

## 7. Next Steps

- Integrate webhook parsing with task executor
- Use git clone/fetch + diff/grep for code analysis
- Publish review comments back to MR/PR
