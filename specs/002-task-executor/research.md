# Research: 任务执行引擎

**Date**: 2026-01-22 | **Feature**: 002-task-executor

## Research Summary

本文档记录任务执行引擎的技术决策与最佳实践研究。

---

## Decision 1: 任务队列实现

**Decision**: 使用 Go channel 作为内存任务队列

**Rationale**:
- Constitution 要求无状态设计，禁止外部数据库
- Go channel 是天然的并发安全队列
- 支持阻塞和非阻塞操作（select + default）
- 队列满时可立即返回错误（非阻塞）

**Implementation Pattern**:
```go
type Queue struct {
    tasks chan *Task
    size  int
}

func (q *Queue) Submit(task *Task) error {
    select {
    case q.tasks <- task:
        return nil
    default:
        return ErrQueueFull
    }
}
```

**Alternatives Considered**:
- 外部消息队列 (Redis/RabbitMQ): 违反无状态原则
- 切片 + 锁: channel 更符合 Go 惯例

---

## Decision 2: Worker Pool 模式

**Decision**: 固定数量 Worker goroutine + 共享任务 channel

**Rationale**:
- Worker 数量可配置，控制并发度
- Worker 从共享 channel 获取任务，自动负载均衡
- Worker 执行完毕后继续获取下一个任务

**Implementation Pattern**:
```go
type WorkerPool struct {
    workers int
    queue   chan *Task
    wg      sync.WaitGroup
}

func (p *WorkerPool) Start(ctx context.Context) {
    for i := 0; i < p.workers; i++ {
        p.wg.Add(1)
        go p.worker(ctx, i)
    }
}

func (p *WorkerPool) worker(ctx context.Context, id int) {
    defer p.wg.Done()
    for {
        select {
        case task := <-p.queue:
            p.execute(task)
        case <-ctx.Done():
            return
        }
    }
}
```

---

## Decision 3: 工作流引擎设计

**Decision**: 步骤驱动 + StepResult 决定下一步

**Rationale**:
- 每个步骤执行后返回 StepResult，包含下一步指示
- 支持动态跳转：NextStep 字段指定步骤名
- 支持并行：ParallelSteps 列表
- 支持异步等待：AsyncCalls 列表
- 支持错误处理：ErrorStep 跳转

**StepResult Structure**:
```go
type StepResult struct {
    NextStep      string       // 下一步名称（空=结束）
    ParallelSteps []string     // 并行执行的步骤列表
    AsyncCalls    []AsyncCall  // 异步调用列表
    ErrorStep     string       // 错误时跳转的步骤
    Error         error        // 执行错误
    Data          any          // 传递给下一步的数据
}
```

---

## Decision 4: 异步调用与等待

**Decision**: 任务进入 waiting 状态，释放 Worker，结果返回后重新入队

**Rationale**:
- LLM 调用耗时 1-2 分钟，阻塞 Worker 会严重限制并发
- 等待期间任务状态为 "waiting"，Worker 可处理其他任务
- 异步结果通过 callback channel 返回
- 结果返回后任务重新入队执行 NextStep

**Implementation Pattern**:
```go
type AsyncManager struct {
    pending map[string]*PendingTask  // task_id -> pending info
    mu      sync.RWMutex
}

func (m *AsyncManager) Wait(task *Task, calls []AsyncCall, nextStep string) {
    m.mu.Lock()
    m.pending[task.ID] = &PendingTask{
        Task:        task,
        Calls:       calls,
        NextStep:    nextStep,
        Remaining:   len(calls),
        Results:     make(map[string]any),
    }
    m.mu.Unlock()
    
    // 任务进入 waiting 状态，Worker 释放
    task.SetStatus(StatusWaiting)
}

func (m *AsyncManager) OnResult(taskID, callID string, result any, err error) {
    // 收到结果后更新 Remaining
    // 全部完成后重新入队
}
```

---

## Decision 5: 并行步骤执行与取消

**Decision**: errgroup + context 取消

**Rationale**:
- Go `errgroup` 支持并行执行，任一失败自动取消
- context 传递取消信号，步骤可检测并退出
- 等待所有步骤结束后再进入 ErrorStep

**Implementation Pattern**:
```go
func (e *Executor) runParallel(ctx context.Context, task *Task, steps []string) error {
    g, gctx := errgroup.WithContext(ctx)
    
    for _, stepName := range steps {
        step := e.getStep(stepName)
        g.Go(func() error {
            return step.Execute(gctx, task)
        })
    }
    
    return g.Wait()  // 任一失败则 gctx 取消
}
```

---

## Decision 6: 任务状态机

**Decision**: 显式状态机，状态变更记录日志

**States**:
- `pending`: 已提交，等待执行
- `running`: 正在执行步骤
- `waiting`: 等待异步结果
- `completed`: 成功完成
- `failed`: 执行失败
- `cancelled`: 已取消

**Transitions**:
```
pending → running (Worker 开始执行)
running → waiting (发起异步调用)
running → completed (最后一步成功)
running → failed (步骤失败且无 ErrorStep)
waiting → running (异步结果返回，重新入队)
waiting → failed (异步调用超时)
* → cancelled (收到取消请求)
```

---

## Decision 7: 异步调用超时

**Decision**: 每个 AsyncCall 独立超时，使用 context.WithTimeout

**Rationale**:
- 不同调用可能需要不同超时（LLM 长，API 短）
- 超时后调用标记为失败，触发错误处理
- 超时后收到的结果应被忽略

**Implementation Pattern**:
```go
type AsyncCall struct {
    ID      string
    Timeout time.Duration
    Handler func(ctx context.Context) (any, error)
}

func (m *AsyncManager) executeCall(call AsyncCall, resultCh chan<- CallResult) {
    ctx, cancel := context.WithTimeout(context.Background(), call.Timeout)
    defer cancel()
    
    result, err := call.Handler(ctx)
    if ctx.Err() == context.DeadlineExceeded {
        err = ErrAsyncTimeout
    }
    
    resultCh <- CallResult{CallID: call.ID, Result: result, Error: err}
}
```

---

## Best Practices Applied

### 1. Context Propagation

- 所有步骤执行接收 context 参数
- 取消信号通过 context 传递
- 异步调用使用独立 context + timeout

### 2. Structured Logging

- 任务状态变更记录日志
- 日志包含 task_id、step_name、status
- 使用 slog 结构化输出

### 3. Graceful Shutdown

- 服务关闭时等待执行中的任务完成
- 使用 sync.WaitGroup 跟踪 Worker
- 超时后强制退出

### 4. Error Wrapping

- 所有错误包含上下文：`fmt.Errorf("execute step %s: %w", name, err)`
- 使用 errors.Is/As 判断错误类型

---

## References

- [Go Concurrency Patterns: Context](https://go.dev/blog/context)
- [Go Concurrency Patterns: Pipelines and cancellation](https://go.dev/blog/pipelines)
- [errgroup package](https://pkg.go.dev/golang.org/x/sync/errgroup)
- [Worker Pool Pattern](https://gobyexample.com/worker-pools)
