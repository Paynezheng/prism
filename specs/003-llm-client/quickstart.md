# Quickstart: LLM Client

**Feature**: 003-llm-client  
**Date**: 2026-01-23

## Prerequisites

- Go 1.22+
- 有效的 OpenAI API 密钥（或兼容提供商）

## Configuration

在 `config/config.yaml` 中添加 LLM 配置：

```yaml
llm:
  default_provider: openai
  log_file: log/llm-usage.log
  stats_flush_interval: 5m
  providers:
    - name: openai
      endpoint: https://api.openai.com/v1
      api_key: ${LLM_API_KEY}       # 从环境变量读取
      default_model: gpt-4o
      timeout: 60s
      max_retries: 3
    - name: deepseek
      endpoint: https://api.deepseek.com/v1
      api_key: ${DEEPSEEK_API_KEY}
      default_model: deepseek-chat
      timeout: 60s
      max_retries: 3
```

## Usage Examples

### 1. 同步调用

```go
import "github.com/paynezheng/ai-review-v2/internal/llm"

// 创建客户端
client, err := llm.NewClient(cfg.LLM)
if err != nil {
    log.Fatal(err)
}

// 同步调用
ctx := context.Background()
resp, err := client.Complete(ctx, &llm.Request{
    Model: "gpt-4o",
    Messages: []llm.Message{
        {Role: "system", Content: "You are a code reviewer."},
        {Role: "user", Content: "Review this code: func main() {}"},
    },
    TaskID:   "task-123",
    TaskType: "code-review",
})

if err != nil {
    // 处理错误
    var llmErr *llm.Error
    if errors.As(err, &llmErr) {
        if llmErr.Retryable {
            // 可重试错误
        }
    }
}

fmt.Println(resp.Content)
fmt.Printf("Tokens: %d prompt, %d completion\n", 
    resp.Usage.PromptTokens, resp.Usage.CompletionTokens)
```

### 2. 异步调用（在工作流中）

```go
import (
    "github.com/paynezheng/ai-review-v2/internal/executor"
    "github.com/paynezheng/ai-review-v2/internal/llm"
)

// 在工作流步骤中
func reviewStep(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
    code := task.Data["code"].(string)
    
    return &executor.StepResult{
        AsyncCalls: []*executor.AsyncCall{
            llmClient.NewAsyncCall(&llm.Request{
                ID:       "review_" + task.ID,
                Model:    "gpt-4o",
                Messages: []llm.Message{
                    {Role: "system", Content: "You are a code reviewer."},
                    {Role: "user", Content: "Review: " + code},
                },
                TaskID:   task.ID,
                TaskType: task.Type,
            }),
        },
        NextStep: "process_review",
    }, nil
}

// 处理结果步骤
func processReviewStep(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
    // 异步结果存储在 task.Data["async_<call_id>"]
    result := task.Data["async_review_"+task.ID].(*llm.Response)
    
    fmt.Println("Review result:", result.Content)
    return &executor.StepResult{}, nil
}
```

### 3. 查询 Token 统计

```go
stats := client.GetStats()
for _, entry := range stats.Stats {
    fmt.Printf("%s/%s: %d requests, %d tokens\n",
        entry.Provider, entry.Model,
        entry.RequestCount, entry.TotalTokens)
}
```

### 4. 指定提供商

```go
resp, err := client.Complete(ctx, &llm.LLMRequest{
    Provider: "deepseek",          // 使用 DeepSeek
    Model:    "deepseek-chat",
    Messages: []llm.Message{...},
})
```

## Log Output

LLM 调用日志写入 `log/llm-usage.log`：

```json
{
  "time": "2026-01-23T10:00:00Z",
  "level": "INFO",
  "msg": "llm_call_completed",
  "trace_id": "abc123",
  "task_id": "task-123",
  "request_id": "chatcmpl-xxx",
  "provider": "openai",
  "model": "gpt-4o",
  "prompt_tokens": 150,
  "completion_tokens": 200,
  "total_tokens": 350,
  "duration_ms": 1500,
  "status": "success",
  "finish_reason": "stop",
  "prompt_summary": "You are a code reviewer..."
}
```

每 5 分钟写入统计汇总：

```json
{
  "time": "2026-01-23T10:05:00Z",
  "level": "INFO",
  "msg": "token_stats_flush",
  "stats": [
    {
      "provider": "openai",
      "model": "gpt-4o",
      "task_type": "code-review",
      "request_count": 42,
      "prompt_tokens": 5000,
      "completion_tokens": 8000,
      "total_tokens": 13000,
      "error_count": 2,
      "avg_duration_ms": 1200
    }
  ]
}
```

## Environment Variables

| Variable | Description |
|----------|-------------|
| `LLM_API_KEY` | OpenAI API 密钥 |
| `DEEPSEEK_API_KEY` | DeepSeek API 密钥 |

## Testing

```bash
# 运行 LLM 模块测试
go test ./internal/llm/...

# 运行集成测试（需要 API 密钥）
LLM_API_KEY=sk-xxx go test ./tests/integration/llm_test.go
```
