# Data Model: 004-git-provider

## Entities

### 1. GitProvider

Represents a Git platform instance configuration (GitLab/GitHub).

| Field | Type | Required | Description | Validation |
|-------|------|----------|-------------|------------|
| `name` | string | yes | Provider identifier (`gitlab` or `github`) | must be one of: `gitlab`, `github` |
| `base_url` | string | yes | API base URL | must be valid HTTPS URL |
| `repo_token` | string | yes | Token for clone/fetch | must be non-empty; read-only scope |
| `api_token` | string | yes | Token for API ops | must be non-empty; write scope |
| `webhook_secret` | string | yes | Secret/token to validate webhook | must be non-empty |
| `instance_id` | string | no | Logical instance name (multi-instance) | optional string |

**Notes**: Token values are sourced from environment variables at runtime and never logged.

### 2. Repository

Represents a repository in the provider and its local clone path.

| Field | Type | Required | Description | Validation |
|-------|------|----------|-------------|------------|
| `provider` | string | yes | Provider name | must match a configured `GitProvider.name` |
| `project_id` | string | yes | GitLab project ID or GitHub repo ID | non-empty |
| `full_name` | string | yes | `group/name` or `owner/name` | non-empty |
| `clone_url` | string | yes | HTTPS clone URL | must be valid HTTPS URL |
| `default_branch` | string | no | Default branch | optional |
| `local_path` | string | yes | Local filesystem path | must be absolute |

### 3. MergeRequest

Represents a GitLab MR or GitHub PR.

| Field | Type | Required | Description | Validation |
|-------|------|----------|-------------|------------|
| `provider` | string | yes | Provider name | must match `GitProvider.name` |
| `repo_full_name` | string | yes | Repository full name | non-empty |
| `mr_number` | int | yes | MR IID (GitLab) or PR number (GitHub) | > 0 |
| `title` | string | yes | MR/PR title | non-empty |
| `description` | string | no | MR/PR description | optional |
| `author` | string | yes | Author username | non-empty |
| `source_branch` | string | yes | Source branch | non-empty |
| `target_branch` | string | yes | Target branch | non-empty |
| `head_sha` | string | no | Latest commit SHA | optional; 40-char hex |
| `state` | string | yes | MR/PR state | `opened`, `merged`, `closed` |
| `changed_files` | []string | no | Paths of changed files | optional |

**State Transitions**:
- `opened` → `merged` (merge event)
- `opened` → `closed` (close event)
- `opened` → `opened` (update/synchronize)

### 4. WebhookEvent

Normalized event after parsing provider-specific payload.

| Field | Type | Required | Description | Validation |
|-------|------|----------|-------------|------------|
| `provider` | string | yes | `gitlab` or `github` | must match configured provider |
| `event_type` | string | yes | Event type | `merge_request`, `pull_request`, `note`, `issue_comment` |
| `action` | string | yes | Action verb | `open`, `update`, `merge`, `close`, `synchronize`, `comment` |
| `repository` | Repository | yes | Repository info | required |
| `merge_request` | MergeRequest | no | MR/PR info | required for MR/PR events |
| `comment` | Comment | no | Comment info | required for comment events |
| `received_at` | time | yes | Event received timestamp | RFC3339 |

### 5. Comment

Represents a comment on MR/PR.

| Field | Type | Required | Description | Validation |
|-------|------|----------|-------------|------------|
| `provider` | string | yes | Provider name | must match `GitProvider.name` |
| `repo_full_name` | string | yes | Repository full name | non-empty |
| `mr_number` | int | yes | MR/PR number | > 0 |
| `comment_id` | string | no | Provider comment ID | optional (after creation) |
| `body` | string | yes | Comment text | non-empty |
| `path` | string | no | File path for line comment | optional |
| `line` | int | no | Line number | > 0 if provided |
| `created_at` | time | no | Creation time | RFC3339 if provided |
| `author` | string | no | Comment author | optional |

## Relationships

- `GitProvider` 1→N `Repository`
- `Repository` 1→N `MergeRequest`
- `MergeRequest` 1→N `Comment`
- `WebhookEvent` → `Repository` (required)
- `WebhookEvent` → `MergeRequest` (conditional)
- `WebhookEvent` → `Comment` (conditional)

## Validation Rules

- `repo_token` and `api_token` MUST be present, different scopes
- `clone_url` MUST be HTTPS
- `local_path` MUST be absolute and under configured base directory
- `webhook_secret` MUST be provided for signature verification
- `action` MUST be consistent with `event_type`

## Derived/Computed Fields

- `local_path` = `${repos_dir}/{trace_id}/{repo_full_name}`
- `merge_request.head_sha` may be derived from API calls when webhook lacks SHA
