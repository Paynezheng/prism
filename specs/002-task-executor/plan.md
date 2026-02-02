# Implementation Plan: 任务执行引擎

**Branch**: `002-task-executor` | **Date**: 2026-01-22 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `/specs/002-task-executor/spec.md`

## Summary

构建任务执行引擎，支持：
- 异步任务执行：HTTP 请求立即返回，Worker Pool 后台处理
- 工作流引擎：步骤编排（串行、并行、异步调用）
- 异步等待：发起 LLM/MCP 调用时释放 Worker，结果返回后恢复执行
- 错误处理：支持 ErrorStep 跳转和并行步骤取消

技术方案：使用 Go channel 实现任务队列，Worker Pool 并发执行，context 传递取消信号。

## Technical Context

**Language/Version**: Go 1.22+  
**Primary Dependencies**: 标准库 `context`, `sync`, `sync/atomic`; 复用 001 的 `net/http`, `slog`, `koanf`  
**Storage**: 无数据库，任务状态仅存内存（无状态设计）  
**Testing**: `go test`, table-driven tests, mock 异步调用  
**Target Platform**: Linux amd64  
**Project Type**: Single backend service（扩展 001）  
**Performance Goals**: 5 Worker 处理 50 个等待任务, 任务启动/恢复延迟 <100ms  
**Constraints**: 任务状态仅存内存，服务重启丢失  
**Scale/Scope**: 单实例处理 1000+ 并发请求

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Stateless Design | ✅ PASS | 任务状态仅存内存，无外部数据库 |
| II. Async Processing | ✅ PASS | 异步任务执行 + Worker Pool 模式 |
| III. Interface First | ✅ PASS | Step、AsyncCall 定义 interface，便于 mock |
| IV. Observability | ✅ PASS | task_id、step_name 结构化日志 |
| Prohibited: CGO | ✅ PASS | 纯 Go 实现 |
| Prohibited: DB | ✅ PASS | 无外部数据库 |
| Prohibited: Heavy Framework | ✅ PASS | 标准库 net/http |

## Project Structure

### Documentation (this feature)

```text
specs/002-task-executor/
├── plan.md              # This file
├── spec.md              # Feature specification
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # API contracts
│   └── api.yaml
├── references/          # 代码模式参考
└── checklists/
    └── requirements.md
```

### Source Code (repository root)

```text
internal/
├── server/                      # 已有 HTTP 服务（001）
│   ├── server.go
│   ├── router.go
│   ├── middleware.go
│   ├── handler_health.go
│   └── handler_task.go          # 新增：任务 API 处理器
├── executor/                    # 新增：任务执行引擎
│   ├── executor.go              # TaskExecutor 核心
│   ├── worker.go                # Worker Pool 实现
│   ├── queue.go                 # 任务队列
│   ├── workflow.go              # Workflow 定义与注册
│   ├── step.go                  # Step 接口与执行
│   ├── result.go                # StepResult 定义
│   ├── async.go                 # AsyncCall 管理
│   ├── parallel.go              # 并行步骤管理
│   └── task.go                  # Task 状态管理
├── config/                      # 已有配置管理（001）
│   └── config.go                # 扩展：ExecutorConfig
└── pkg/
    ├── logger/                  # 已有（001）
    └── traceid/                 # 已有（001）

cmd/
└── server/
    └── main.go                  # 扩展：初始化 TaskExecutor
```

**Structure Decision**: 在 001 基础上新增 `internal/executor/` 包，保持模块隔离。任务 API 处理器放在 `server/handler_task.go`，复用现有中间件。

## Complexity Tracking

*No violations - all Constitution checks passed.*

---

## Phase Outputs

### Phase 0: Research (Complete)

- ✅ [research.md](./research.md) - 技术决策与最佳实践

### Phase 1: Design & Contracts (Complete)

- ✅ [data-model.md](./data-model.md) - 核心实体定义
- ✅ [contracts/api.yaml](./contracts/api.yaml) - OpenAPI 3.0 规范
- ✅ [quickstart.md](./quickstart.md) - 快速开始指南

### Phase 2: Task Generation (Complete)

- ✅ [tasks.md](./tasks.md) - 实现任务清单（31 个任务，全部完成）

### Phase 3: Implementation (Complete)

- ✅ internal/executor/ - 任务执行引擎核心实现
- ✅ internal/server/handler_task.go - HTTP API 处理器
- ✅ internal/config/config.go - 配置扩展
- ✅ cmd/server/workflows.go - 演示工作流

---

## Next Steps

All phases complete. Feature 002 implementation is finished.

---

## Related Features

- **001-http-server-skeleton**: HTTP 服务基础框架（本 feature 依赖）
