# Implementation Plan: LLM Client

**Branch**: `003-llm-client` | **Date**: 2026-01-23 | **Spec**: [spec.md](spec.md)
**Input**: Feature specification from `/specs/003-llm-client/spec.md`

## Summary

实现 LLM 客户端模块，支持同步/异步调用 OpenAI 兼容 API，集成现有 AsyncCall 机制。包含独立日志记录、内存 token 统计、定期汇总写入功能。

## Technical Context

**Language/Version**: Go 1.22+  
**Primary Dependencies**: 标准库 `net/http`、`encoding/json`、`slog`；复用现有 `internal/executor` AsyncCall 机制  
**Storage**: 本地日志文件 `log/llm-usage.log`（无数据库）  
**Testing**: Go 标准测试 `go test`，table-driven tests  
**Target Platform**: Linux server  
**Project Type**: Single project  
**Performance Goals**: 同步调用 95% 请求在 30 秒内返回  
**Constraints**: 无外部数据库依赖、无 CGO  
**Scale/Scope**: 支持多提供商配置，按模型/提供商/任务类型分组统计

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Evidence |
|-----------|--------|----------|
| I. Stateless Design | ✅ PASS | 仅使用内存统计 + 日志文件，无数据库依赖 |
| II. Async Processing | ✅ PASS | 异步 LLM 调用集成现有 AsyncCall 机制，任务进入 waiting 状态释放 Worker |
| III. Interface First | ✅ PASS | 定义 `LLMProvider` 接口，OpenAI 为首个实现 |
| IV. Observability | ✅ PASS | 独立日志文件、结构化日志、token 统计、trace_id 追踪 |
| 禁止项：CGO | ✅ PASS | 纯 Go 实现，使用标准库 HTTP 客户端 |
| 禁止项：外部数据库 | ✅ PASS | 无数据库依赖 |
| 禁止项：重量级框架 | ✅ PASS | 无额外 Web 框架 |

## Project Structure

### Documentation (this feature)

```text
specs/003-llm-client/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output (OpenAPI schemas)
└── tasks.md             # Phase 2 output
```

### Source Code (repository root)

```text
internal/
├── llm/                      # LLM 客户端模块（新增）
│   ├── client.go             # LLMClient 接口和实现
│   ├── provider.go           # LLMProvider 接口
│   ├── openai.go             # OpenAI 提供商实现
│   ├── request.go            # LLMRequest 结构
│   ├── response.go           # LLMResponse 结构
│   ├── errors.go             # 结构化错误定义
│   ├── config.go             # LLM 配置结构
│   ├── logger.go             # 独立日志记录器
│   ├── stats.go              # Token 统计和汇总
│   └── retry.go              # 重试策略
├── config/
│   └── config.go             # 扩展 LLMConfig
└── executor/
    └── (复用现有 AsyncCall)

config/
└── config.yaml.template      # 新增 llm 配置节

log/
└── llm-usage.log             # LLM 调用独立日志

tests/
└── integration/
    └── llm_test.go           # LLM 集成测试
```

**Structure Decision**: 新建 `internal/llm/` 包，遵循 Constitution 目录结构规范。复用现有 `executor.AsyncCall` 实现异步调用。

## Complexity Tracking

> No violations to justify - design follows all Constitution principles.
