# Feature Specification: Git Provider Integration

**Feature Branch**: `004-git-provider`  
**Created**: 2026-01-26  
**Status**: Draft  
**Input**: User description: "gitlab/github交互模块：webhook解析、评论发布删除、代码拉取和git操作、双access_token配置"

## User Scenarios & Testing

### User Story 1 - Webhook 请求解析与任务触发 (Priority: P1)

作为 AI 代码审查服务，我需要接收 GitLab/GitHub 的 Webhook 请求，解析 MR/PR 事件，自动触发代码审查任务。

**Why this priority**: Webhook 是整个系统的入口，没有 webhook 解析就无法自动触发审查流程，是最基础的功能。

**Independent Test**: 可通过发送模拟的 GitLab MR webhook 请求到 `/webhook` 端点，验证请求被正确解析并创建审查任务。

**Acceptance Scenarios**:

1. **Given** 服务已启动并监听 `/webhook` 端点, **When** GitLab 发送 MR 创建事件, **Then** 系统解析事件并创建代码审查任务
2. **Given** 收到 MR 更新事件（新增 commit）, **When** 解析 webhook payload, **Then** 系统识别变更并触发增量审查
3. **Given** 收到非 MR 相关事件（如 push 到非 MR 分支）, **When** 解析 webhook payload, **Then** 系统忽略该事件并返回 200 OK
4. **Given** 收到无效或格式错误的 webhook 请求, **When** 解析失败, **Then** 返回 400 错误并记录日志

---

### User Story 2 - 仓库代码拉取与本地 Git 操作 (Priority: P1)

作为代码审查任务，我需要将目标仓库代码拉取到本地，并执行 git diff、grep 等操作获取代码变更和上下文信息。

**Why this priority**: 代码审查的核心是分析代码变更，没有本地代码就无法获取 diff 和上下文，是审查流程的基础。

**Independent Test**: 配置有效的 access_token，验证可以 clone 指定仓库到本地，并执行 git diff 获取两个 commit 之间的变更。

**Acceptance Scenarios**:

1. **Given** 配置了有效的仓库读取 access_token, **When** 请求拉取指定仓库, **Then** 仓库被 clone 到本地临时目录
2. **Given** 仓库已存在于本地, **When** 请求更新代码, **Then** 执行 git fetch 更新而非重新 clone
3. **Given** 本地有仓库代码, **When** 请求获取两个 commit 之间的 diff, **Then** 返回变更的文件列表和具体 diff 内容
4. **Given** 需要获取代码上下文, **When** 请求 grep 搜索或读取特定文件, **Then** 返回匹配的代码内容
5. **Given** access_token 无效或过期, **When** 尝试 clone 仓库, **Then** 返回认证错误并记录日志

---

### User Story 3 - MR/PR 评论发布与管理 (Priority: P2)

作为代码审查服务，我需要将审查结果以评论形式发布到 MR/PR，并支持更新或删除已有评论。

**Why this priority**: 评论是审查结果输出的主要方式，但可以先手动查看结果，评论功能可在核心审查完成后添加。

**Independent Test**: 调用评论发布接口，验证评论成功创建在指定的 MR 上；调用删除接口，验证评论被移除。

**Acceptance Scenarios**:

1. **Given** 配置了有效的评论 access_token, **When** 请求发布 MR 评论, **Then** 评论成功创建并返回评论 ID
2. **Given** 已存在的评论 ID, **When** 请求更新评论内容, **Then** 评论内容被更新
3. **Given** 已存在的评论 ID, **When** 请求删除评论, **Then** 评论被删除
4. **Given** access_token 无权限写评论, **When** 尝试发布评论, **Then** 返回权限错误
5. **Given** 需要获取 MR 基本信息, **When** 请求 MR 详情, **Then** 返回 MR 标题、分支、作者等信息

---

### User Story 4 - GitHub 平台支持 (Priority: P3)

作为系统管理员，我需要支持 GitHub 平台，使用相同的接口处理 GitHub 的 webhook 和 API 操作。

**Why this priority**: GitLab 是主要使用平台，GitHub 支持可以后续迭代添加。

**Independent Test**: 配置 GitHub webhook，验证 PR 事件被正确解析；配置 GitHub token，验证可以发布 PR 评论。

**Acceptance Scenarios**:

1. **Given** 收到 GitHub PR webhook 事件, **When** 解析 payload, **Then** 正确识别为 GitHub 平台并提取 PR 信息
2. **Given** 配置了 GitHub access_token, **When** 请求发布 PR 评论, **Then** 评论成功创建在 GitHub PR 上

---

### Edge Cases

- 当 webhook 请求缺少必要的签名验证头时，应拒绝请求并返回 401
- 当 clone 大型仓库超时时，应支持配置超时时间并返回超时错误
- 当本地存储空间不足时，应返回明确的错误并清理失败的临时目录
- 当 GitLab/GitHub API 返回 rate limit 错误时，应进行适当的重试
- 当 MR 已被合并或关闭时，应根据配置决定是否继续审查

## Requirements

### Functional Requirements

- **FR-001**: 系统 MUST 提供 `/webhook` 端点接收 GitLab/GitHub 的 webhook 请求
- **FR-002**: 系统 MUST 支持解析 GitLab MR 事件（open、update、merge、close）
- **FR-003**: 系统 MUST 验证 webhook 请求的签名/token（GitLab 使用 X-Gitlab-Token）
- **FR-004**: 系统 MUST 支持使用 access_token 通过 HTTPS 方式 clone 仓库到本地
- **FR-005**: 系统 MUST 支持本地 git 操作：fetch、diff、log、show
- **FR-006**: 系统 MUST 支持在本地代码中搜索和读取文件内容
- **FR-007**: 系统 MUST 支持发布、更新、删除 GitLab MR 评论
- **FR-008**: 系统 MUST 支持获取 MR 基本信息（标题、分支、作者、变更文件列表）
- **FR-009**: 系统 MUST 使用两个独立的 access_token 配置：
  - **repo_token**: 仓库读取权限，用于 clone/fetch 代码
  - **api_token**: API 操作权限，用于读写评论和获取 MR 信息
- **FR-010**: 系统 MUST 支持配置多个 GitLab/GitHub 实例（私有部署）
- **FR-011**: 系统 MUST 支持配置本地仓库存储目录
- **FR-012**: 系统 SHOULD 支持 GitHub PR 事件解析和 API 操作
- **FR-013**: 系统 MUST 支持 clone/fetch 操作的超时配置
- **FR-014**: 系统 MUST 支持本地仓库的自动清理策略（基于时间或空间）

### Key Entities

- **GitProvider**: Git 平台配置（GitLab/GitHub），包含实例 URL、token 配置、webhook secret
- **Repository**: 仓库信息，包含项目 ID、仓库路径、本地存储路径
- **MergeRequest**: MR/PR 信息，包含 MR ID、源分支、目标分支、作者、变更文件
- **WebhookEvent**: Webhook 事件，包含事件类型、平台、项目信息、MR 信息
- **Comment**: 评论信息，包含评论 ID、内容、位置（行号、文件）

## Success Criteria

### Measurable Outcomes

- **SC-001**: Webhook 请求在 100ms 内完成解析并返回响应
- **SC-002**: 中型仓库（<1GB）的首次 clone 在 5 分钟内完成
- **SC-003**: 已存在仓库的 fetch 更新在 30 秒内完成
- **SC-004**: 评论发布操作在 2 秒内完成
- **SC-005**: 系统能正确处理 95% 以上的 GitLab MR webhook 事件格式

## Assumptions

- 假设使用 GitLab API v4（当前主流版本）
- 假设 access_token 通过配置文件提供，支持环境变量引用
- 假设本地 git 命令可用（通过 exec 调用系统 git）
- 假设 webhook secret 用于验证请求来源，防止伪造
- 假设仓库存储在本地文件系统的临时目录中
## Git 模块异步执行设计

### 异步执行需求

Git 操作（特别是 Clone 和 Fetch）是长耗时的阻塞操作，需要支持异步执行以避免阻塞 executor worker 线程。

### 操作分类

| 操作 | 典型耗时 | I/O 类型 | 异步支持 |
|------|----------|----------|----------|
| `Clone` | 10s-5min | 网络+磁盘 | ✅ 必须 |
| `Fetch` | 5-30s | 网络+磁盘 | ✅ 必须 |
| `FetchMergeRequestRefs` | 5-30s | 网络+磁盘 | ✅ 必须 |
| `FetchGitLabMergeRequest` | 5-30s | 网络+磁盘 | ✅ 必须 |
| `Diff` | 100ms-2s | 磁盘+CPU | ✅ 推荐 |
| `Grep` | 100ms-1s | 磁盘+CPU | ✅ 推荐 |
| `ReadFile` | <100ms | 磁盘 | ⚪ 不需要 |
| `ListFiles` | <100ms | 磁盘 | ⚪ 不需要 |
| `Checkout` | <500ms | 磁盘 | ⚪ 不需要 |
| `Cleanup` | <500ms | 磁盘 | ⚪ 不需要 |

### 异步执行功能需求

- **FR-015**: Git Clone/Fetch 操作 MUST 提供异步执行封装，返回 `executor.AsyncCall` 结构
- **FR-016**: 异步操作 MUST 支持通过 context 进行取消
- **FR-017**: 异步操作 MUST 支持独立的超时配置
- **FR-018**: 异步操作完成后 MUST 将结果存储到 task.Data 中供后续步骤使用
- **FR-019**: 所有 git 操作 MUST 同时提供同步和异步两种调用方式

### 异步执行性能指标

- **SC-006**: Clone 操作 MUST 在启动后 100ms 内释放 executor worker 线程
- **SC-007**: 多个并行异步操作（如 clone + 获取 MR 信息）SHOULD 比串行执行更快完成

### 异步 API 设计

```go
// 同步调用（阻塞）
repoDir, err := gitClient.Clone(ctx, traceID, repoURL, repoFullName, token)

// 异步调用（返回 AsyncCall 供 executor 使用）
asyncCall := gitClient.AsyncClone(traceID, repoURL, repoFullName, token)
// 在 workflow step 中使用：
return &executor.StepResult{
    AsyncCalls: []*executor.AsyncCall{asyncCall},
    NextStep:   "process_diff",
}
```

### 异步结果命名约定

异步操作完成后，结果存储在 `task.Data` 中，key 格式为 `async_{call_id}`：

| AsyncCall ID | 结果 Key | 结果类型 |
|--------------|----------|----------|
| `clone_{repo}` | `async_clone_{repo}` | `map[string]any{"repo_dir": string}` |
| `fetch_{trace_id}` | `async_fetch_{trace_id}` | `nil` (仅错误检查) |
| `diff_{trace_id}` | `async_diff_{trace_id}` | `[]DiffResult` |
| `grep_{trace_id}` | `async_grep_{trace_id}` | `*GrepResult` |