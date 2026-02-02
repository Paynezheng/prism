# Feature Specification: 任务执行引擎

**Feature Branch**: `002-task-executor`  
**Created**: 2026-01-22  
**Status**: Draft  
**Input**: 拆分自 001-http-server-skeleton 的任务执行引擎需求

## Clarifications

### Session 2026-01-22

- Q: 子任务执行失败时的行为？ → A: 可指定跳转到异常处理步骤（如 "on_error"），由该步骤决定后续行为
- Q: 并行子任务失败时的处理？ → A: 立即取消其他并行子任务，进入异常处理步骤
- Q: 步骤执行结果如何决定下一步？ → A: 步骤返回 NextStep 字段指定下一步名称，支持动态跳转
- Q: 如何定义并行子任务？ → A: 步骤返回 ParallelSteps 列表，引擎同时启动这些步骤，全部完成后进入 NextStep
- Q: 异步调用超时处理？ → A: 每个异步调用可配置独立超时，超时视为该调用失败，触发错误处理逻辑

## User Scenarios & Testing *(mandatory)*

### User Story 6 - 异步任务执行 (Priority: P1)

作为开发人员，我希望服务支持异步任务执行，以便 HTTP 请求可以立即返回，后台处理耗时任务。

**Why this priority**: AI 评审任务耗时较长（1-2分钟），必须异步处理避免 HTTP 超时。

**Independent Test**: 提交任务后立即返回 task_id，通过日志确认任务在后台执行。

**Acceptance Scenarios**:

1. **Given** 服务正常运行，**When** 提交一个任务，**Then** 立即返回 HTTP 202 和 task_id，任务在后台执行
2. **Given** 提交多个任务，**When** Worker Pool 未满，**Then** 任务并行执行
3. **Given** 提交大量任务超过队列容量，**When** 队列已满，**Then** 返回 HTTP 503 并提示稍后重试
4. **Given** 服务收到 SIGTERM，**When** 有任务正在执行，**Then** 等待任务完成后再关闭

---

### User Story 7 - 任务工作流引擎 (Priority: P1)

作为开发人员，我希望任务由多个步骤组成，支持定义不同的工作流，支持串行、并行、异步步骤编排，以便灵活处理不同类型的任务。

**Why this priority**: 不同任务（Review、Reply）有不同的处理流程，需要统一的工作流引擎支持复杂的步骤编排。

**Independent Test**: 注册一个包含串行、并行、异步步骤的工作流，验证任务按预期执行。

**Acceptance Scenarios**:

1. **Given** 注册了 "review" 工作流，**When** 提交 type="review" 的任务，**Then** 从起始步骤开始执行
2. **Given** 步骤返回 NextStep="step_b"，**When** 该步骤完成，**Then** 引擎跳转到 step_b 执行
3. **Given** 步骤返回 ParallelSteps=["a","b","c"]，**When** 执行到该步骤，**Then** 引擎同时启动 a、b、c 三个步骤
4. **Given** 并行步骤 a、b、c 全部完成，**When** 检查结果，**Then** 引擎进入 NextStep 指定的下一步
5. **Given** 步骤返回错误且指定 ErrorStep="on_error"，**When** 执行失败，**Then** 引擎跳转到 on_error 步骤
6. **Given** 步骤返回错误且未指定 ErrorStep，**When** 执行失败，**Then** 任务标记为 failed

---

### User Story 8 - 异步步骤等待 (Priority: P1)

作为开发人员，我希望步骤可以发起异步调用并释放 Worker，每个异步调用可配置独立超时，以便在等待 LLM/MCP 响应时不阻塞 Worker。

**Why this priority**: LLM 调用耗时 1-2 分钟，如果阻塞 Worker 会严重限制并发处理能力。

**Independent Test**: 发起 10 个包含异步步骤的任务，验证 5 个 Worker 可以处理，不会阻塞。

**Acceptance Scenarios**:

1. **Given** 步骤返回 AsyncCalls 列表，**When** 执行到该步骤，**Then** 任务进入 "waiting" 状态，Worker 释放
2. **Given** 任务在等待异步结果，**When** 所有结果返回，**Then** 任务重新入队，执行 NextStep
3. **Given** 步骤发起多个并行异步调用，**When** 所有调用完成，**Then** 任务才恢复执行
4. **Given** 异步调用配置超时 60s，**When** 超过 60s 未返回，**Then** 该调用标记为超时失败，触发错误处理
5. **Given** 异步调用超时后结果返回，**When** 引擎收到结果，**Then** 忽略该结果，不影响当前任务状态

---

### User Story 8.5 - 并行步骤失败处理 (Priority: P1)

作为开发人员，我希望并行步骤中任一失败时能取消其他步骤并进入错误处理，以便快速响应异常情况。

**Why this priority**: 并行执行时如果一个关键步骤失败，继续执行其他步骤可能浪费资源或导致不一致状态。

**Independent Test**: 启动 3 个并行步骤，让其中一个失败，验证其他两个被取消，任务进入 ErrorStep。

**Acceptance Scenarios**:

1. **Given** 正在执行并行步骤 a、b、c，**When** 步骤 a 返回错误，**Then** 引擎向 b、c 发送取消信号
2. **Given** 步骤 b 收到取消信号，**When** 步骤 b 正在执行，**Then** 步骤 b 应检测信号并尽快退出
3. **Given** 所有并行步骤都已结束（成功/失败/取消），**When** 引擎检测到，**Then** 进入 ErrorStep 指定的异常处理步骤
4. **Given** 并行步骤未指定 ErrorStep，**When** 任一步骤失败，**Then** 任务标记为 failed

---

### User Story 9 - 任务状态查询 (Priority: P3)

作为开发人员，我希望可以查询任务状态，以便调试和监控任务执行情况。

**Why this priority**: 主要用于开发调试，生产环境通过日志监控，优先级较低。

**Independent Test**: 提交任务后通过 API 查询任务状态，验证状态变化正确。

**Acceptance Scenarios**:

1. **Given** 任务已提交，**When** 查询 `GET /tasks/{id}`，**Then** 返回任务当前状态
2. **Given** 任务正在执行，**When** 查询状态，**Then** 返回 status="running" 和 current_step
3. **Given** 任务已完成，**When** 查询状态，**Then** 返回 status="completed"
4. **Given** 任务 ID 不存在，**When** 查询状态，**Then** 返回 HTTP 404

---

### Edge Cases

- 任务执行过程中 panic，任务标记为失败，Worker 不崩溃继续处理其他任务
- 异步调用返回错误时，任务可以选择重试或直接失败（由步骤逻辑决定）
- 服务重启时，内存中的等待任务会丢失（无状态设计，可接受）
- 并行步骤中某一步骤失败时，其他并行步骤收到取消信号，应尽快退出
- 并行步骤收到取消信号但未能及时退出时，引擎等待所有步骤结束后再进入 ErrorStep
- 步骤返回的 NextStep 名称不存在时，任务标记为失败并记录错误日志
- 步骤同时返回 ParallelSteps 和 NextStep 时，先执行并行步骤，完成后进入 NextStep
- 异步调用超时后，即使结果稍后返回也应忽略，避免状态混乱

## Requirements *(mandatory)*

### Functional Requirements

#### 任务执行器

- **FR-013**: 服务 MUST 提供 TaskExecutor 组件管理任务执行
- **FR-014**: TaskExecutor MUST 支持注册多种 Workflow（工作流）
- **FR-015**: Workflow MUST 由多个 Step（步骤）组成
- **FR-016**: Step 执行后 MUST 返回 StepResult，包含下一步指示
- **FR-017**: StepResult MUST 支持以下字段：NextStep（下一步名称）、ParallelSteps（并行步骤列表）、AsyncCalls（异步调用列表）、Error（错误信息）
- **FR-018**: 当 Step 返回 NextStep 时，引擎 MUST 跳转到指定步骤执行
- **FR-019**: 当 Step 返回 ParallelSteps 时，引擎 MUST 同时启动所有并行步骤
- **FR-020**: 并行步骤全部完成后，引擎 MUST 进入 StepResult 指定的 NextStep
- **FR-021**: 当 Step 返回 AsyncCalls 时，任务 MUST 进入 waiting 状态，Worker 释放
- **FR-022**: 异步调用完成后，任务 MUST 自动恢复执行 NextStep
- **FR-023**: 多个异步调用 MUST 支持并行执行，全部完成后才恢复任务
- **FR-024**: 每个 AsyncCall MUST 支持配置独立超时时间，超时视为调用失败
- **FR-025**: TaskExecutor MUST 使用 Worker Pool 控制并发数，可配置 Worker 数量
- **FR-026**: 任务队列满时 MUST 返回错误，不阻塞调用方
- **FR-027**: 任务执行过程 MUST 输出结构化日志，包含 task_id、step_name、status
- **FR-028**: 服务关闭时 MUST 等待执行中的任务完成（受关闭超时限制）

#### 错误处理与分支跳转

- **FR-029**: Step 返回错误时，MUST 可以指定 ErrorStep 字段跳转到异常处理步骤
- **FR-030**: 如果 Step 未指定 ErrorStep，任务 MUST 标记为 failed
- **FR-031**: 并行步骤中任一步骤失败时，引擎 MUST 立即取消其他未完成的并行步骤
- **FR-032**: 并行步骤取消后，引擎 MUST 等待所有并行步骤结束（成功/失败/取消），再进入 ErrorStep
- **FR-033**: 异步调用超时时，MUST 触发该调用的错误处理逻辑，由步骤决定是否影响整个任务

#### 任务状态

- **FR-034**: 任务 MUST 有以下状态：pending、running、waiting、completed、failed、cancelled
- **FR-035**: 任务状态变更 MUST 记录日志
- **FR-036**: 服务 SHOULD 提供 `GET /tasks/{id}` 端点查询任务状态（可选）

### Key Entities

*详见 [data-model.md](./data-model.md)*

核心实体：TaskExecutor, Workflow, Step, StepResult, Task, AsyncCall, AsyncManager, ParallelContext

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-007**: 5 个 Worker 可同时处理 50 个等待异步结果的任务（因为等待时释放 Worker）
- **SC-008**: 任务从提交到开始执行的延迟不超过 100ms（队列未满时）
- **SC-009**: 异步结果返回后，任务恢复执行的延迟不超过 100ms

## Assumptions

- 任务状态仅存储在内存中，服务重启会丢失未完成任务（无状态设计）
- 异步调用的具体实现（LLM/MCP 客户端）由后续 Specify 定义，本规范只定义框架接口

## Related Features

- **001-http-server-skeleton**: HTTP 服务基础框架（本 feature 依赖）
