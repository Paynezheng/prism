# Data Model: LLM Client

**Feature**: 003-llm-client  
**Date**: 2026-01-23

## Entities

### LLMRequest

请求参数，用于发起 LLM 调用。

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| ID | string | Yes | 请求唯一标识（用于日志追踪） |
| Provider | string | No | 提供商名称（空则使用默认） |
| Model | string | Yes | 模型名称（如 gpt-4o） |
| Messages | []Message | Yes | 对话消息列表 |
| Temperature | float64 | No | 生成温度（0-2，默认 0.7） |
| MaxTokens | int | No | 最大输出 token 数 |
| TaskID | string | No | 关联的任务 ID |
| TaskType | string | No | 任务类型（用于统计分组） |
| Timeout | time.Duration | No | 请求超时（覆盖默认配置） |

### Message

对话消息。

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| Role | string | Yes | 角色：system / user / assistant |
| Content | string | Yes | 消息内容 |

### LLMResponse

LLM 响应结果。

| Field | Type | Description |
|-------|------|-------------|
| ID | string | 响应 ID（来自 API） |
| Model | string | 实际使用的模型 |
| Content | string | 生成的文本内容 |
| FinishReason | string | 结束原因：stop / length / content_filter |
| Usage | TokenUsage | Token 使用统计 |
| DurationMs | int64 | 请求耗时（毫秒） |

### TokenUsage

Token 使用量。

| Field | Type | Description |
|-------|------|-------------|
| PromptTokens | int | 输入 token 数 |
| CompletionTokens | int | 输出 token 数 |
| TotalTokens | int | 总 token 数 |

### LLMError

结构化错误信息。

| Field | Type | Description |
|-------|------|-------------|
| Type | string | 错误类型：timeout / rate_limit / auth / invalid_request / server_error |
| Message | string | 错误消息 |
| Retryable | bool | 是否可重试 |
| StatusCode | int | HTTP 状态码 |

### ProviderConfig

提供商配置。

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| Name | string | Yes | 提供商名称（唯一标识） |
| Endpoint | string | Yes | API 端点 URL |
| APIKey | string | Yes | API 密钥（支持环境变量引用） |
| DefaultModel | string | No | 默认模型 |
| Timeout | time.Duration | No | 默认超时（默认 60s） |
| MaxRetries | int | No | 最大重试次数（默认 3） |

### LLMConfig

LLM 模块配置。

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| DefaultProvider | string | No | 默认提供商名称 |
| Providers | []ProviderConfig | Yes | 提供商列表 |
| LogFile | string | No | 日志文件路径（默认 log/llm-usage.log） |
| StatsFlushInterval | time.Duration | No | 统计写入间隔（默认 5m） |

### StatsKey

统计分组键。

| Field | Type | Description |
|-------|------|-------------|
| Provider | string | 提供商名称 |
| Model | string | 模型名称 |
| TaskType | string | 任务类型 |

### StatsValue

统计值。

| Field | Type | Description |
|-------|------|-------------|
| RequestCount | int64 | 请求总数 |
| PromptTokens | int64 | 输入 token 总数 |
| CompletionTokens | int64 | 输出 token 总数 |
| TotalTokens | int64 | Token 总数 |
| ErrorCount | int64 | 错误次数 |
| TotalDurationMs | int64 | 总耗时（毫秒） |

## Relationships

```
LLMConfig
    └── ProviderConfig[] (1:N)

LLMRequest
    └── Message[] (1:N)

LLMResponse
    └── TokenUsage (1:1)

TokenStats
    └── map[StatsKey]*StatsValue (1:N)
```

## State Transitions

### LLM 调用状态（内部）

```
[Created] → [Sending] → [Success]
                     → [Retrying] → [Sending]
                     → [Failed]
                     → [Timeout]
```

### 与 Task Executor 集成

```
Task [running] → LLM AsyncCall → Task [waiting]
                                      ↓
                              LLM Response received
                                      ↓
                              Task [running] (恢复执行)
```
