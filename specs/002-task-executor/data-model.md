# Data Model: 任务执行引擎

**Date**: 2026-01-22 | **Feature**: 002-task-executor

## Core Entities

### 1. Task

任务实体，表示一个待执行的工作流实例。

```go
type Task struct {
    ID          string           // 唯一标识 (UUID)
    Type        string           // 工作流类型 (e.g., "review", "reply")
    Status      TaskStatus       // 当前状态
    CurrentStep string           // 当前执行的步骤名
    Input       map[string]any   // 输入数据
    Data        map[string]any   // 步骤间传递的数据
    Error       string           // 错误信息 (如有)
    CreatedAt   time.Time        // 创建时间
    StartedAt   time.Time        // 开始执行时间
    FinishedAt  time.Time        // 完成时间
    TraceID     string           // 请求追踪 ID
    mu          sync.RWMutex     // 保护状态访问
}

type TaskStatus string

const (
    StatusPending   TaskStatus = "pending"   // 等待执行
    StatusRunning   TaskStatus = "running"   // 正在执行
    StatusWaiting   TaskStatus = "waiting"   // 等待异步结果
    StatusCompleted TaskStatus = "completed" // 成功完成
    StatusFailed    TaskStatus = "failed"    // 执行失败
    StatusCancelled TaskStatus = "cancelled" // 已取消
)
```

### 2. Workflow

工作流定义，包含步骤集合和起始步骤。

```go
type Workflow struct {
    Name      string           // 工作流名称
    StartStep string           // 起始步骤名
    Steps     map[string]Step  // 步骤名 -> 步骤实现
}
```

### 3. Step

步骤接口，定义单个工作单元。

```go
type Step interface {
    // Name 返回步骤名称
    Name() string
    
    // Execute 执行步骤逻辑
    // ctx 携带取消信号，task 包含当前任务状态和数据
    Execute(ctx context.Context, task *Task) (*StepResult, error)
}
```

### 4. StepResult

步骤执行结果，指示下一步行为。

```go
type StepResult struct {
    // NextStep 下一步名称，空字符串表示工作流结束
    NextStep string
    
    // ParallelSteps 需要并行执行的步骤列表
    // 非空时，先并行执行这些步骤，全部完成后进入 NextStep
    ParallelSteps []string
    
    // AsyncCalls 异步调用列表
    // 非空时，任务进入 waiting 状态，释放 Worker
    // 全部调用完成后恢复执行 NextStep
    AsyncCalls []*AsyncCall
    
    // ErrorStep 错误时跳转的步骤名
    // 步骤返回错误时，若 ErrorStep 非空则跳转，否则任务标记为 failed
    ErrorStep string
    
    // Data 传递给下一步的数据，会合并到 Task.Data
    Data map[string]any
}
```

### 5. AsyncCall

异步调用定义。

```go
type AsyncCall struct {
    ID       string                                       // 调用唯一标识
    Timeout  time.Duration                                // 超时时间
    Handler  func(ctx context.Context) (any, error)       // 调用处理函数
    OnResult func(result any, err error) *StepResult      // 结果处理回调
}
```

### 6. TaskExecutor

任务执行器，管理工作流、队列和 Worker。

```go
type TaskExecutor struct {
    workflows    map[string]*Workflow   // 注册的工作流
    queue        chan *Task             // 任务队列
    asyncManager *AsyncManager          // 异步调用管理
    taskStore    *TaskStore             // 任务状态存储
    config       *ExecutorConfig        // 配置
    logger       *slog.Logger           // 日志器
    wg           sync.WaitGroup         // Worker 等待组
    ctx          context.Context        // 取消上下文
    cancel       context.CancelFunc     // 取消函数
}

type ExecutorConfig struct {
    WorkerCount int           // Worker 数量，默认 5
    QueueSize   int           // 队列容量，默认 100
}
```

**Methods**:
```go
// NewExecutor 创建新的任务执行器
func NewExecutor(config *ExecutorConfig, logger *slog.Logger) *TaskExecutor

// RegisterWorkflow 注册工作流
func (e *TaskExecutor) RegisterWorkflow(workflow *Workflow) error

// Submit 提交任务，非阻塞，队列满时返回错误
func (e *TaskExecutor) Submit(task *Task) error

// GetTask 获取任务状态
func (e *TaskExecutor) GetTask(id string) (*Task, error)

// CancelTask 取消任务
func (e *TaskExecutor) CancelTask(id string) error

// Start 启动 Worker Pool
func (e *TaskExecutor) Start()

// Shutdown 优雅关闭，等待任务完成
func (e *TaskExecutor) Shutdown(timeout time.Duration) error
```

### 7. AsyncManager

异步调用管理器。

```go
type AsyncManager struct {
    pending  map[string]*PendingTask   // task_id -> 等待中的任务
    executor *TaskExecutor              // 执行器引用（用于重新入队）
    mu       sync.RWMutex              // 保护 pending map
    logger   *slog.Logger              // 日志器
}

type PendingTask struct {
    Task        *Task                    // 原任务
    Calls       []*AsyncCall             // 异步调用列表
    NextStep    string                   // 完成后执行的步骤
    ErrorStep   string                   // 错误时跳转的步骤
    Remaining   int32                    // 剩余未完成调用数 (atomic)
    Results     map[string]any           // 调用结果
    Errors      map[string]error         // 调用错误
    mu          sync.Mutex               // 保护 Results/Errors
}
```

**Methods**:
```go
// Wait 将任务置为等待状态，发起异步调用
func (m *AsyncManager) Wait(task *Task, result *StepResult)

// OnCallComplete 处理异步调用完成
func (m *AsyncManager) OnCallComplete(taskID, callID string, result any, err error)
```

### 8. TaskStore

任务状态存储（内存）。

```go
type TaskStore struct {
    tasks map[string]*Task   // task_id -> Task
    mu    sync.RWMutex       // 保护 tasks map
}
```

**Methods**:
```go
// Save 保存任务
func (s *TaskStore) Save(task *Task)

// Get 获取任务
func (s *TaskStore) Get(id string) (*Task, bool)

// Delete 删除任务
func (s *TaskStore) Delete(id string)
```

### 9. ParallelContext

并行步骤执行上下文。

```go
type ParallelContext struct {
    Task       *Task              // 原任务
    Steps      []string           // 并行步骤列表
    NextStep   string             // 全部完成后的下一步
    ErrorStep  string             // 错误时跳转的步骤
    Results    map[string]*StepResult  // 步骤结果
    Errors     map[string]error        // 步骤错误
    mu         sync.Mutex         // 保护 Results/Errors
}
```

## Entity Relationships

```
┌─────────────────────────────────────────────────────────────────┐
│                       TaskExecutor                              │
│  - workflows: map[string]*Workflow                              │
│  - queue: chan *Task                                            │
│  - asyncManager: *AsyncManager                                  │
│  - taskStore: *TaskStore                                        │
└──────────────────────────┬──────────────────────────────────────┘
                           │ manages
           ┌───────────────┼───────────────┐
           ▼               ▼               ▼
    ┌────────────┐  ┌─────────────┐  ┌──────────────┐
    │  Workflow  │  │ TaskStore   │  │ AsyncManager │
    │  - Steps   │  │ - tasks     │  │ - pending    │
    └─────┬──────┘  └──────┬──────┘  └──────┬───────┘
          │                │                │
          ▼                ▼                ▼
    ┌──────────┐    ┌──────────┐    ┌─────────────┐
    │   Step   │    │   Task   │    │ PendingTask │
    │  Execute │    │ - Status │    │ - Calls     │
    └────┬─────┘    └──────────┘    │ - Results   │
         │                          └─────────────┘
         ▼
    ┌──────────────┐
    │  StepResult  │
    │ - NextStep   │
    │ - AsyncCalls │
    │ - Parallel   │
    └──────────────┘
```

## Configuration Extension

扩展现有 Config 结构：

```go
// 在 internal/config/config.go 中添加
type Config struct {
    Server   ServerConfig   `koanf:"server"`
    Log      LogConfig      `koanf:"log"`
    Executor ExecutorConfig `koanf:"executor"`  // 新增
}

type ExecutorConfig struct {
    WorkerCount int `koanf:"worker_count"` // Worker 数量，默认 5
    QueueSize   int `koanf:"queue_size"`   // 队列容量，默认 100
}

func DefaultExecutorConfig() ExecutorConfig {
    return ExecutorConfig{
        WorkerCount: 5,
        QueueSize:   100,
    }
}
```

## Validation Summary

| Entity | Field | Rule |
|--------|-------|------|
| Task | ID | 非空，UUID 格式 |
| Task | Type | 非空，已注册的工作流名 |
| Task | Status | 有效的 TaskStatus 枚举值 |
| Workflow | Name | 非空 |
| Workflow | StartStep | 非空，存在于 Steps 中 |
| StepResult | NextStep | 若非空，必须存在于 Workflow.Steps |
| StepResult | ParallelSteps | 每个步骤名必须存在于 Workflow.Steps |
| AsyncCall | ID | 非空 |
| AsyncCall | Timeout | > 0 |
| ExecutorConfig | WorkerCount | >= 1 |
| ExecutorConfig | QueueSize | >= 1 |
