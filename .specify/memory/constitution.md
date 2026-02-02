<!--
  Sync Impact Report
  ==================
  Version change: N/A → 1.0.0 (initial)
  Added principles:
    - I. Stateless Design (无状态设计)
    - II. Async Processing (异步处理)
    - III. Interface First (接口优先)
    - IV. Observability (可观测性)
  Added sections:
    - Technology Stack
    - Code Standards
    - Storage & Logging
    - Governance
  Templates status:
    - .specify/templates/plan-template.md ✅ compatible
    - .specify/templates/spec-template.md ✅ compatible
    - .specify/templates/tasks-template.md ✅ compatible
  Follow-up TODOs: None
-->

# AI Review Service Constitution

一个基于 Go 的 AI 代码评审服务，接收 GitLab/GitHub 的 webhook 请求，对 MR/PR 进行自动化代码评审。

## Core Principles

### I. Stateless Design (无状态设计)

服务 MUST 保持无状态，支持水平扩展。

- 服务实例之间 MUST NOT 共享内存状态
- MUST NOT 依赖任何外部数据库（MySQL/Redis/PostgreSQL）
- 必要的持久化数据 MUST 仅存储到日志和本地文件（用于问题排查）
- 每个请求 MUST 能够被任意实例独立处理

**Rationale**: 无状态设计确保服务可以轻松水平扩展，简化部署和运维复杂度。

### II. Async Processing (异步处理)

Webhook 处理 MUST 采用异步模式，快速响应后台处理。

- Webhook 接收后 MUST 立即返回 200，异步处理评审任务
- MUST 使用内存队列 + Worker Pool 模式
- Worker 数量 MUST 可配置
- 任务处理失败 SHOULD 记录日志，不阻塞其他任务

**Rationale**: 异步处理避免 webhook 超时，提高系统吞吐量和可靠性。

### III. Interface First (接口优先)

核心组件 MUST 先定义 interface，再实现具体逻辑。

- 所有核心组件（Git 客户端、LLM 客户端、评论发布器等）MUST 定义 interface
- GitLab 和 GitHub MUST 实现同一 interface，便于统一调用
- interface 设计 MUST 便于测试 mock
- 新增实现 MUST NOT 修改已有 interface 签名（遵循开闭原则）

**Rationale**: 接口优先便于单元测试、mock 依赖，并支持未来扩展更多平台。

### IV. Observability (可观测性)

系统 MUST 具备完整的可观测性，便于问题排查。

- 所有请求 MUST 有唯一的 `trace_id`
- 关键步骤 MUST 输出结构化日志（使用 `slog`）
- 日志 MUST 包含：trace_id、repo、mr_id、duration_ms 等关键字段
- 错误 MUST 包装上下文：`fmt.Errorf("operation: %w", err)`

**Rationale**: 良好的可观测性是快速定位和解决生产问题的基础。

## Technology Stack

| 组件 | 选择 | 原因 |
|------|------|------|
| 语言 | Go 1.22+ | 高性能、原生并发支持 |
| HTTP | 标准库 `net/http` | 无外部依赖，足够满足需求 |
| 配置 | `knadh/koanf/v2` | 轻量、支持热重载 |
| 日志 | `slog` (标准库) | Go 1.21+ 内置，结构化日志 |
| LLM | `sashabaranov/go-openai` | 成熟稳定，支持多模型 |
| GitLab API | `xanzy/go-gitlab` | 官方推荐 |
| GitHub API | `google/go-github/v60` | 官方维护 |
| MCP | `mark3labs/mcp-go` | 主流 Go MCP 实现 |

### Prohibited

- ❌ CGO（影响交叉编译和部署, 不能依赖机器 glibc 环境）
- ❌ 外部数据库依赖（违反无状态原则）
- ❌ 重量级 Web 框架（如 gin/echo，标准库足够）

## Code Standards

### 目录结构

```
ai-review-v2/
├── cmd/server/main.go        # 入口
├── internal/
│   ├── server/               # HTTP 服务
│   ├── webhook/              # Webhook 解析
│   ├── git/                  # GitLab/GitHub API 封装
│   ├── diff/                 # Diff 解析
│   ├── llm/                  # LLM 客户端
│   ├── prompt/               # Prompt 模板
│   ├── filter/               # 评审过滤
│   ├── chunk/                # 请求分块
│   ├── comment/              # 评论发布
│   ├── conversation/         # AI 对话
│   ├── mcp/                  # MCP 集成
│   ├── config/               # 配置管理
│   ├── queue/                # 任务队列
│   └── storage/              # 本地文件存储
├── pkg/                      # 可复用公共包
├── config/                   # 配置文件
└── .specify/                 # Spec Kit 规范文档
```

### 命名规范

- 文件名：小写下划线 `webhook_handler.go`
- 包名：小写单词 `webhook`, `llm`
- 接口名：动词+er 或描述性名词 `Fetcher`, `Publisher`
- 错误变量：`Err` 前缀 `ErrNotFound`

### 错误处理

- 所有错误 MUST 包装上下文：`fmt.Errorf("fetch diff: %w", err)`
- MUST 使用 `errors.Is()` 和 `errors.As()` 判断错误类型
- MUST NOT 使用 `panic` 处理业务错误

### 测试要求

- 核心逻辑 MUST 有单元测试
- MUST 使用 table-driven tests
- MUST mock 外部依赖（API、LLM）
- 目标覆盖率：70%+

### 并发规范

- MUST 使用 `context.Context` 传递取消信号和超时
- MUST 使用 `sync.WaitGroup` 等待 goroutine 完成
- MUST 避免 goroutine 泄漏，确保有退出机制

## Storage & Logging

### 日志格式

```json
{
  "time": "2026-01-21T10:00:00Z",
  "level": "INFO",
  "msg": "review completed",
  "trace_id": "abc123",
  "repo": "myorg/myrepo",
  "mr_id": "42",
  "duration_ms": 1500
}
```

### 本地文件存储

```
.ai-review-data/
├── requests/                 # 原始请求归档
│   └── 2026-01-21/
│       └── {trace_id}.json
├── reviews/                  # 评审结果归档
│   └── 2026-01-21/
│       └── {trace_id}.json
└── conversations/            # 对话历史（TTL 48h）
    └── {mr_id}/
        └── {comment_id}.json
```

### 敏感信息

- Token/API Key MUST 只能通过环境变量传入
- MUST NOT 在配置文件或日志中出现明文密钥
- MUST NOT 在日志中打印完整代码内容（可打印摘要/行数）

## Governance

本 Constitution 是项目开发的最高准则，所有规范和代码 MUST 遵循。

### 修订流程

1. 提出修订 PR，说明变更原因
2. 影响评估：列出受影响的模块和文档
3. 版本更新：遵循语义化版本
   - MAJOR：不兼容的原则变更或删除
   - MINOR：新增原则或章节
   - PATCH：措辞澄清、格式修正

### 合规检查

- 所有 PR MUST 验证是否符合本 Constitution
- Spec 和 Plan 文档 MUST 引用相关原则
- 违反原则的代码 MUST 在 PR 中说明理由并获得批准

**Version**: 1.0.0 | **Ratified**: 2026-01-21 | **Last Amended**: 2026-01-21

