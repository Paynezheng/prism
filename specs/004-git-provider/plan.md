# Implementation Plan: 004-git-provider

**Branch**: `004-git-provider` | **Date**: 2026-01-26 | **Spec**: [spec.md](spec.md)
**Input**: Feature specification from `/specs/004-git-provider/spec.md`

## Summary

Feature 004-git-provider 实现 GitLab/GitHub 集成模块，为 AI 代码评审系统提供代码获取和评论发布能力。核心功能包括：

1. **Webhook 事件解析**：支持 GitLab/GitHub MergeRequest 相关事件解析
2. **代码仓库操作**：Clone 代码仓库并执行本地 Git 操作（diff、grep）
3. **API 交互**：获取 MR 详情、发布/删除评论

模块采用双 Token 配置机制：`repo_token` 用于代码 Clone，`api_token` 用于 API 调用。本模块是评审流水线的入口（Webhook 触发）和出口（评论反馈），通过 `GitProvider` 接口抽象 GitLab/GitHub 差异。

## Technical Context

**Language/Version**: Go 1.22+  
**Primary Dependencies**: xanzy/go-gitlab, google/go-github/v60  
**Storage**: 本地文件系统（Clone 目录 + 临时文件）  
**Testing**: go test (table-driven tests, mock HTTP)  
**Target Platform**: Linux server  
**Project Type**: single (internal package)  
**Performance Goals**: Webhook 响应 < 200ms, Clone 超时 5min  
**Constraints**: 无 CGO 依赖, 无外部数据库  
**Scale/Scope**: 支持单仓库多 MR 并发处理

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Evidence |
|-----------|--------|----------|
| I. Stateless Design | ✅ PASS | Clone 目录按请求隔离，任务完成后清理 |
| II. Async Processing | ✅ PASS | Webhook 快速响应，通过 Executor 异步处理 |
| III. Interface First | ✅ PASS | GitProvider 接口定义优先，支持多平台扩展 |
| IV. Observability | ✅ PASS | 使用 trace_id 追踪，slog 结构化日志 |
| Prohibited: CGO | ✅ PASS | 使用纯 Go 库 xanzy/go-gitlab |
| Prohibited: External DB | ✅ PASS | 仅使用本地文件系统 |
| Prohibited: Heavy Framework | ✅ PASS | 使用 net/http 标准库 |

**Pre-Design Gate**: ✅ ALL PASSED

**Post-Design Gate**: ✅ ALL PASSED (design artifacts generated)

## Project Structure

### Documentation (this feature)

```text
specs/004-git-provider/
├── plan.md              # This file
├── research.md          # Phase 0: GitLab/GitHub API 研究
├── data-model.md        # Phase 1: 数据模型定义
├── quickstart.md        # Phase 1: 快速入门指南
├── contracts/           # Phase 1: API 契约
│   └── api.yaml         # OpenAPI 定义
└── tasks.md             # Phase 2: 实现任务列表
```

### Source Code (repository root)

```text
internal/
├── gitprovider/          # Git 平台集成主模块
│   ├── provider.go       # GitProvider 接口定义
│   ├── gitlab.go         # GitLab 实现
│   ├── github.go         # GitHub 实现
│   ├── repository.go     # Repository 结构
│   ├── merge_request.go  # MergeRequest 结构
│   ├── comment.go        # Comment 结构和操作
│   ├── errors.go         # 错误定义
│   └── config.go         # 配置结构
├── webhook/              # Webhook 解析模块
│   ├── parser.go         # 事件解析器
│   ├── gitlab.go         # GitLab webhook 解析
│   ├── github.go         # GitHub webhook 解析
│   ├── event.go          # 事件结构定义
│   ├── validator.go      # Secret 验证
│   └── errors.go         # 错误定义
└── git/                  # 本地 Git 操作模块
    ├── client.go         # Git CLI 封装
    ├── clone.go          # Clone 操作
    ├── diff.go           # Diff 操作
    ├── grep.go           # Grep 操作
    ├── cleanup.go        # 清理操作
    └── errors.go         # 错误定义
```

**Structure Decision**: 采用三模块设计：`gitprovider`（平台 API 封装）、`webhook`（事件解析）、`git`（本地操作），遵循 Constitution 目录结构规范。

## Complexity Tracking

> 无违规需要说明。设计完全符合 Constitution 原则。
