# Research: LLM Client

**Feature**: 003-llm-client  
**Date**: 2026-01-23  
**Status**: Complete

## Research Tasks

### 1. OpenAI Chat Completions API 格式

**Question**: OpenAI 兼容 API 的请求和响应格式是什么？

**Decision**: 使用 OpenAI Chat Completions API v1 格式

**Rationale**: 这是事实标准，DeepSeek、Moonshot、Azure OpenAI 等都兼容此格式

**Request Format**:
```json
{
  "model": "gpt-4o",
  "messages": [
    {"role": "system", "content": "You are a code reviewer."},
    {"role": "user", "content": "Review this code: ..."}
  ],
  "temperature": 0.7,
  "max_tokens": 4096
}
```

**Response Format**:
```json
{
  "id": "chatcmpl-xxx",
  "object": "chat.completion",
  "created": 1234567890,
  "model": "gpt-4o-2024-08-06",
  "choices": [{
    "index": 0,
    "message": {"role": "assistant", "content": "..."},
    "finish_reason": "stop"
  }],
  "usage": {
    "prompt_tokens": 13,
    "completion_tokens": 18,
    "total_tokens": 31
  }
}
```

**Alternatives considered**: 
- 使用第三方 SDK（如 `sashabaranov/go-openai`）- 增加依赖，但接口更稳定
- 自定义格式 - 不兼容主流提供商

---

### 2. Token 统计获取方式

**Question**: 如何从 LLM API 获取 token 使用量？

**Decision**: 从 API 响应的 `usage` 字段直接解析

**Rationale**: 所有 OpenAI 兼容 API 都在响应中返回 `usage` 对象

**Implementation**:
- 非流式响应：直接从 `response.usage` 获取
- 流式响应：需设置 `stream_options: {"include_usage": true}`，最后一个 chunk 包含 usage

**Alternatives considered**:
- 本地 tokenizer 估算 - 不准确，不同模型 tokenizer 不同
- 调用单独的 token 计数 API - 额外请求开销

---

### 3. Go HTTP 客户端最佳实践

**Question**: Go 中实现 HTTP 客户端的最佳实践？

**Decision**: 使用标准库 `net/http`，复用 `http.Client` 实例

**Rationale**: 标准库足够满足需求，无需引入第三方 HTTP 库

**Best Practices**:
```go
client := &http.Client{
    Timeout: 60 * time.Second,
    Transport: &http.Transport{
        MaxIdleConns:        100,
        MaxIdleConnsPerHost: 10,
        IdleConnTimeout:     90 * time.Second,
    },
}
```

**Key Points**:
- 复用 `http.Client` 实例（连接池）
- 设置合理的超时时间
- 使用 `context.Context` 支持取消

---

### 4. 重试策略设计

**Question**: LLM 调用失败时如何重试？

**Decision**: 指数退避重试，仅对可重试错误进行重试

**Rationale**: 避免雪崩效应，同时快速恢复瞬时故障

**Implementation**:
- 默认重试 3 次
- 退避时间：1s, 2s, 4s（指数增长）
- 可重试错误：429 (Rate Limit), 500, 502, 503, 504
- 不可重试错误：400, 401, 403, 404

**Formula**: `delay = baseDelay * 2^attempt + jitter`

---

### 5. 独立日志文件实现

**Question**: 如何实现独立的 LLM 日志文件？

**Decision**: 创建单独的 `slog.Logger` 实例，输出到 `log/llm-usage.log`

**Rationale**: 与主日志分离，便于 token 消耗分析和成本追踪

**Implementation**:
```go
file, _ := os.OpenFile("log/llm-usage.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
llmLogger := slog.New(slog.NewJSONHandler(file, nil))
```

**Log Entry Fields**:
- `time`, `level`, `msg`
- `trace_id`, `task_id`, `request_id`
- `provider`, `model`
- `prompt_tokens`, `completion_tokens`, `total_tokens`
- `duration_ms`, `status`, `finish_reason`
- `prompt_summary` (前 100 字符)

---

### 6. 内存统计与定期写入

**Question**: 如何实现内存 token 统计和定期汇总写入？

**Decision**: 使用带锁的 map 结构，启动独立 goroutine 定期写入

**Rationale**: 简单高效，满足统计需求

**Implementation**:
```go
type TokenStats struct {
    mu    sync.RWMutex
    stats map[StatsKey]*StatsValue  // key: provider+model+taskType
}

type StatsKey struct {
    Provider string
    Model    string
    TaskType string
}

type StatsValue struct {
    RequestCount     int64
    PromptTokens     int64
    CompletionTokens int64
    TotalTokens      int64
    ErrorCount       int64
    TotalDurationMs  int64
}
```

**Periodic Flush**:
```go
ticker := time.NewTicker(5 * time.Minute)  // 可配置
go func() {
    for range ticker.C {
        stats.FlushToLog()
    }
}()
```

---

### 7. 与 AsyncCall 机制集成

**Question**: 如何集成现有的 executor.AsyncCall？

**Decision**: 提供辅助函数创建 LLM AsyncCall

**Rationale**: 复用现有机制，保持架构一致性

**Implementation**:
```go
// 在工作流步骤中使用
func NewLLMAsyncCall(client *LLMClient, req *LLMRequest) *executor.AsyncCall {
    return &executor.AsyncCall{
        ID:      "llm_" + req.ID,
        Timeout: req.Timeout,
        Handler: func(ctx context.Context) (any, error) {
            return client.Complete(ctx, req)
        },
    }
}
```

**Usage in Workflow**:
```go
return &executor.StepResult{
    AsyncCalls: []*executor.AsyncCall{
        llm.NewLLMAsyncCall(client, &llm.LLMRequest{
            Model:  "gpt-4o",
            Prompt: "Review this code...",
        }),
    },
    NextStep: "process_review",
}, nil
```

---

## Summary

所有技术问题已解决，无 NEEDS CLARIFICATION 项。设计符合 Constitution 原则：

| 原则 | 符合性 |
|------|--------|
| 无状态设计 | ✅ 仅内存统计 + 日志文件 |
| 异步处理 | ✅ 集成 AsyncCall |
| 接口优先 | ✅ LLMProvider 接口 |
| 可观测性 | ✅ 独立日志 + 结构化字段 |
