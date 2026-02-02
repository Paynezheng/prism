# Research: 004-git-provider

## 1. GitLab Webhook 格式

### 1.1 Merge Request Events

**Decision**: 使用 GitLab Webhook `merge_request` 事件类型

**Rationale**: GitLab 提供结构化的 JSON payload，包含完整的 MR 信息

**事件类型**:
- `open`: 新建 MR
- `update`: 更新 MR（推送新 commit）
- `merge`: MR 合并
- `close`: MR 关闭

**关键字段**:
```json
{
  "object_kind": "merge_request",
  "event_type": "merge_request",
  "project": {
    "id": 123,
    "name": "my-project",
    "web_url": "https://gitlab.example.com/group/my-project",
    "git_http_url": "https://gitlab.example.com/group/my-project.git",
    "git_ssh_url": "git@gitlab.example.com:group/my-project.git"
  },
  "object_attributes": {
    "iid": 42,
    "title": "Add new feature",
    "description": "Feature description",
    "source_branch": "feature-branch",
    "target_branch": "main",
    "state": "opened",
    "action": "open|update|merge|close"
  }
}
```

**Secret 验证**: 
- Header: `X-Gitlab-Token`
- 比较方式: 字符串直接比较（非 HMAC）

**Alternatives considered**: 
- GitLab CI/CD Pipelines API: 不适用，我们需要 webhook 触发

### 1.2 Note Events (评论)

**Decision**: 监听 `note` 事件用于 AI 对话功能

**关键字段**:
```json
{
  "object_kind": "note",
  "event_type": "note",
  "project": { ... },
  "merge_request": {
    "iid": 42,
    "title": "Add new feature"
  },
  "object_attributes": {
    "id": 1234,
    "note": "Comment content",
    "noteable_type": "MergeRequest"
  }
}
```

## 2. GitHub Webhook 格式

### 2.1 Pull Request Events

**Decision**: 使用 GitHub Webhook `pull_request` 事件类型

**Rationale**: 与 GitLab MR 对应，提供相似的功能

**关键字段**:
```json
{
  "action": "opened|synchronize|closed",
  "pull_request": {
    "number": 42,
    "title": "Add new feature",
    "body": "Description",
    "head": {
      "ref": "feature-branch",
      "sha": "abc123"
    },
    "base": {
      "ref": "main"
    }
  },
  "repository": {
    "id": 123,
    "name": "my-repo",
    "full_name": "owner/my-repo",
    "clone_url": "https://github.com/owner/my-repo.git"
  }
}
```

**Secret 验证**:
- Header: `X-Hub-Signature-256`
- 算法: HMAC-SHA256
- 格式: `sha256=<signature>`

**Alternatives considered**:
- GitHub Apps: 更复杂的权限模型，P3 优先级中考虑

### 2.2 Issue Comment Events

**Decision**: 使用 `issue_comment` 事件处理 PR 评论

**注意**: GitHub PR 评论通过 `issue_comment` 事件触发

## 3. GitLab API v4

### 3.1 MergeRequest API

**Decision**: 使用 `xanzy/go-gitlab` 库

**Rationale**: 
- 官方推荐的 Go 客户端
- 类型安全
- 活跃维护

**关键接口**:

```go
// 获取 MR 详情
client.MergeRequests.GetMergeRequest(pid, mr, opt)

// 获取 MR 变更
client.MergeRequests.GetMergeRequestChanges(pid, mr, opt)

// 发布评论
client.Notes.CreateMergeRequestNote(pid, mr, opt)

// 删除评论
client.Notes.DeleteMergeRequestNote(pid, mr, noteID)
```

**认证方式**:
- Private Token: `PRIVATE-TOKEN` header
- OAuth2 Token: `Authorization: Bearer <token>`

### 3.2 Diff 评论 (Discussion)

**Decision**: 使用 Discussion API 实现行级评论

```go
// 创建 Discussion（行级评论）
client.Discussions.CreateMergeRequestDiscussion(pid, mr, opt)
// opt.Position 指定文件和行号
```

## 4. GitHub API v3/GraphQL

### 4.1 Pull Request API

**Decision**: 使用 `google/go-github/v60` 库

**Rationale**:
- 官方 Go 客户端
- 支持 REST 和 GraphQL
- 类型安全

**关键接口**:

```go
// 获取 PR 详情
client.PullRequests.Get(ctx, owner, repo, number)

// 获取 PR 文件变更
client.PullRequests.ListFiles(ctx, owner, repo, number, opt)

// 发布评论
client.Issues.CreateComment(ctx, owner, repo, number, comment)

// 删除评论
client.Issues.DeleteComment(ctx, owner, repo, commentID)
```

### 4.2 Review Comments (行级评论)

```go
// 创建 Review Comment
client.PullRequests.CreateComment(ctx, owner, repo, number, comment)
// comment.Path, comment.Line 指定位置
```

## 5. 代码 Clone 策略

### 5.1 浅克隆

**Decision**: 使用 `--depth=1` 浅克隆 + fetch specific commit

**Rationale**:
- 减少网络传输和磁盘占用
- 对于 diff 操作，只需要两个 commit

**命令序列**:
```bash
# 1. 浅克隆
git clone --depth=1 --single-branch -b <target_branch> <url> <dir>

# 2. Fetch source commit
git fetch origin <source_sha>:refs/heads/<source_branch> --depth=1

# 3. 执行 diff
git diff <target_branch>...<source_branch>
```

**Alternatives considered**:
- 完整克隆: 网络和存储开销过大
- git archive: 无法执行 diff
- API 获取 diff: 大 diff 可能超时，且无法执行 grep

### 5.2 认证方式

**Decision**: URL 嵌入 Token

**格式**:
- GitLab: `https://oauth2:<token>@gitlab.example.com/group/repo.git`
- GitHub: `https://<token>@github.com/owner/repo.git`

**安全注意**: Token 仅在内存中使用，不记录日志

## 6. 本地 Git 操作

### 6.1 Diff 操作

**Decision**: 使用 `git diff --unified=3` 生成标准 unified diff

**参数**:
```bash
git diff --unified=3 --no-color <base>..<head> -- [paths...]
```

### 6.2 Grep 操作

**Decision**: 使用 `git grep` 在指定 commit 中搜索

**参数**:
```bash
git grep -n -e <pattern> <commit> -- [paths...]
```

## 7. 双 Token 配置

### 7.1 配置结构

**Decision**: 分离 `repo_token` 和 `api_token`

**Rationale**:
- `repo_token`: 需要 read_repository 权限，用于 Clone
- `api_token`: 需要 api 权限，用于发布评论

**配置示例**:
```yaml
gitlab:
  base_url: "https://gitlab.example.com"
  repo_token: "${GITLAB_REPO_TOKEN}"  # Clone 权限
  api_token: "${GITLAB_API_TOKEN}"    # API 权限
  webhook_secret: "${GITLAB_WEBHOOK_SECRET}"

github:
  base_url: "https://api.github.com"
  repo_token: "${GITHUB_REPO_TOKEN}"
  api_token: "${GITHUB_API_TOKEN}"
  webhook_secret: "${GITHUB_WEBHOOK_SECRET}"
```

**Alternatives considered**:
- 单 Token: 权限过大，不符合最小权限原则
- OAuth App: 配置复杂，不适合服务端场景

## 8. 临时目录管理

### 8.1 目录结构

**Decision**: 使用 trace_id 隔离工作目录

```text
.ai-review-data/
└── repos/
    └── {trace_id}/
        └── {repo_name}/
            └── ... (cloned files)
```

### 8.2 清理策略

**Decision**: 任务完成后立即清理

**实现**:
- 使用 `defer` 确保清理
- 使用 `os.RemoveAll` 递归删除

**Alternatives considered**:
- TTL 定期清理: 增加复杂度，不需要
- 保留用于调试: 通过配置项控制
