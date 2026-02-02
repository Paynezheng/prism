# Quickstart: 任务执行引擎

**Date**: 2026-01-22 | **Feature**: 002-task-executor

## Prerequisites

- Go 1.22+ installed
- 已完成 001-http-server-skeleton 实现

## Quick Setup

### 1. 配置 Executor

在 `config/config.yaml` 中添加：

```yaml
server:
  host: "0.0.0.0"
  port: 16642
  read_timeout: 30s
  write_timeout: 30s
  shutdown_timeout: 30s

log:
  level: info
  format: json

# 新增：任务执行器配置
executor:
  worker_count: 5     # Worker 数量
  queue_size: 100     # 任务队列容量
```

### 2. 注册工作流

```go
// 定义步骤
type HelloStep struct{}

func (s *HelloStep) Name() string { return "hello" }

func (s *HelloStep) Execute(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
    log.Info("executing hello step", "task_id", task.ID)
    return &executor.StepResult{
        NextStep: "world",
        Data:     map[string]any{"message": "Hello"},
    }, nil
}

type WorldStep struct{}

func (s *WorldStep) Name() string { return "world" }

func (s *WorldStep) Execute(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
    msg := task.Data["message"].(string)
    log.Info("executing world step", "task_id", task.ID, "message", msg)
    return &executor.StepResult{}, nil // NextStep 空 = 工作流结束
}

// 注册工作流
workflow := &executor.Workflow{
    Name:      "hello-world",
    StartStep: "hello",
    Steps: map[string]executor.Step{
        "hello": &HelloStep{},
        "world": &WorldStep{},
    },
}
exec.RegisterWorkflow(workflow)
```

### 3. 提交任务

```bash
# 提交任务
curl -X POST http://localhost:16642/api/v1/tasks \
  -H "Content-Type: application/json" \
  -d '{"type": "hello-world", "input": {"name": "test"}}'
```

预期响应：
```json
{
  "task_id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "pending"
}
```

### 4. 查询任务状态

```bash
curl http://localhost:16642/api/v1/tasks/550e8400-e29b-41d4-a716-446655440000
```

预期响应：
```json
{
  "task_id": "550e8400-e29b-41d4-a716-446655440000",
  "type": "hello-world",
  "status": "completed",
  "current_step": "",
  "created_at": "2026-01-22T10:00:00Z",
  "finished_at": "2026-01-22T10:00:01Z"
}
```

## Configuration Reference

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `executor.worker_count` | int | `5` | Worker 数量 |
| `executor.queue_size` | int | `100` | 任务队列容量 |

### Environment Variable Override

```bash
export AI_REVIEW_EXECUTOR_WORKER_COUNT=10
export AI_REVIEW_EXECUTOR_QUEUE_SIZE=200
```

## Advanced Usage

### 并行步骤

```go
func (s *ParallelDispatchStep) Execute(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
    return &executor.StepResult{
        ParallelSteps: []string{"step_a", "step_b", "step_c"},
        NextStep:      "merge_results",
    }, nil
}
```

### 异步调用

```go
func (s *LLMCallStep) Execute(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
    return &executor.StepResult{
        AsyncCalls: []*executor.AsyncCall{
            {
                ID:      "llm-call",
                Timeout: 2 * time.Minute,
                Handler: func(ctx context.Context) (any, error) {
                    // 调用 LLM API
                    return llmClient.Complete(ctx, prompt)
                },
            },
        },
        NextStep: "process_llm_result",
    }, nil
}
```

### 错误处理

```go
func (s *RiskyStep) Execute(ctx context.Context, task *executor.Task) (*executor.StepResult, error) {
    result, err := doRiskyThing()
    if err != nil {
        return &executor.StepResult{
            ErrorStep: "handle_error",  // 跳转到错误处理步骤
        }, err
    }
    return &executor.StepResult{NextStep: "next"}, nil
}
```

## Task States

```
pending → running → completed
              ↓
          waiting → running (异步结果返回)
              ↓
          failed (超时或错误)
              ↓
          cancelled (取消请求)
```

## API Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/api/v1/tasks` | POST | 提交新任务 |
| `/api/v1/tasks/{id}` | GET | 查询任务状态 |
| `/api/v1/tasks/{id}` | DELETE | 取消任务 |

## Troubleshooting

### 队列已满 (503)

```json
{"error": "queue full, try again later"}
```

**解决方案**:
- 增加 `executor.queue_size` 配置
- 增加 `executor.worker_count` 加快处理

### 工作流未注册 (400)

```json
{"error": "workflow not found: unknown-type"}
```

**解决方案**:
- 确保工作流已通过 `RegisterWorkflow()` 注册
- 检查请求中的 `type` 字段拼写

### 步骤未找到 (500)

日志中出现：
```json
{"level": "ERROR", "msg": "step not found", "step_name": "missing_step"}
```

**解决方案**:
- 检查 StepResult.NextStep 或 ParallelSteps 中的步骤名
- 确保所有引用的步骤都在 Workflow.Steps 中注册
