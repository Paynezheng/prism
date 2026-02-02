---

description: "Task list for feature implementation"
---

# Tasks: 任务执行引擎

**Input**: Design documents from /specs/002-task-executor/
**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/

**Tests**: Not requested in spec.md — no test tasks included.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: [ID] [P?] [Story] Description

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US6, US7)
- Include exact file paths in descriptions

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project initialization and basic structure

- [X] T001 Create executor package files in internal/executor/{executor.go,worker.go,queue.go,workflow.go,step.go,result.go,async.go,parallel.go,task.go,store.go,errors.go}
- [X] T002 Add executor config defaults to config/config.yaml

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core infrastructure that MUST be complete before ANY user story can be implemented

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T003 Add ExecutorConfig and defaults in internal/config/config.go
- [X] T004 Load and validate executor config in internal/config/loader.go and internal/config/errors.go
- [X] T005 Implement Task and TaskStatus (state helpers/log hooks) in internal/executor/task.go
- [X] T006 Implement TaskStore Save/Get/Delete in internal/executor/store.go
- [X] T007 Define executor errors (ErrQueueFull, ErrWorkflowNotFound, ErrTaskNotFound) in internal/executor/errors.go

**Checkpoint**: Foundation ready - user story implementation can now begin in parallel

---

## Phase 3: User Story 6 - 异步任务执行 (Priority: P1) 🎯 MVP

**Goal**: 提交任务立即返回，后台 Worker Pool 执行，队列满返回 503，支持优雅关闭。

**Independent Test**: 提交任务立即返回 task_id，并从日志确认后台执行。

### Implementation for User Story 6

- [X] T008 [P] [US6] Implement non-blocking queue submit with capacity check in internal/executor/queue.go
- [X] T009 [P] [US6] Implement Worker Pool start/loop with context cancel in internal/executor/worker.go
- [X] T010 [US6] Implement TaskExecutor Start/Submit/Shutdown wiring queue + workers in internal/executor/executor.go
- [X] T011 [US6] Implement POST /api/v1/tasks handler + request/response structs in internal/server/handler_task.go
- [X] T012 [US6] Register POST /api/v1/tasks route in internal/server/router.go
- [X] T013 [US6] Initialize TaskExecutor and register workflows in cmd/server/main.go and internal/server/server.go
- [X] T014 [US6] Ensure graceful shutdown waits for executor in internal/server/server.go

**Checkpoint**: User Story 6 should be fully functional and testable independently

---

## Phase 4: User Story 7 - 任务工作流引擎 (Priority: P1)

**Goal**: 支持工作流定义与 Step 编排，串行执行与 NextStep 跳转。

**Independent Test**: 注册包含串行步骤的工作流，验证步骤按 NextStep 执行。

### Implementation for User Story 7

- [X] T015 [P] [US7] Implement Step interface and StepResult struct in internal/executor/step.go and internal/executor/result.go
- [X] T016 [P] [US7] Implement Workflow struct + registry validation in internal/executor/workflow.go
- [X] T017 [US7] Implement sequential step execution with NextStep in internal/executor/executor.go
- [X] T018 [US7] Implement ErrorStep jump and unknown-step validation in internal/executor/executor.go

**Checkpoint**: User Story 7 should be independently functional

---

## Phase 5: User Story 8 - 异步步骤等待 (Priority: P1)

**Goal**: 步骤发起异步调用后释放 Worker，结果返回后恢复执行。

**Independent Test**: 10 个含异步步骤任务由 5 个 Worker 处理，等待期间 Worker 不阻塞。

### Implementation for User Story 8

- [X] T019 [P] [US8] Implement AsyncCall + AsyncManager structures in internal/executor/async.go
- [X] T020 [US8] Implement waiting state transitions in internal/executor/task.go and internal/executor/async.go
- [X] T021 [US8] Integrate StepResult.AsyncCalls handling in internal/executor/executor.go
- [X] T022 [US8] Implement async timeout handling + requeue on completion in internal/executor/async.go

**Checkpoint**: User Story 8 should be independently functional

---

## Phase 6: User Story 8.5 - 并行步骤失败处理 (Priority: P1)

**Goal**: 并行步骤任一失败时取消其他步骤并进入 ErrorStep。

**Independent Test**: 并行 a/b/c 中 a 失败后，b/c 被取消并进入 ErrorStep。

### Implementation for User Story 8.5

- [X] T023 [P] [US8.5] Implement parallel execution helper with errgroup + context in internal/executor/parallel.go
- [X] T024 [US8.5] Integrate ParallelSteps handling + cancellation in internal/executor/executor.go

**Checkpoint**: User Story 8.5 should be independently functional

---

## Phase 7: User Story 9 - 任务状态查询 (Priority: P3)

**Goal**: 提供任务状态查询与取消接口。

**Independent Test**: 提交任务后通过 GET 查询状态变化，DELETE 取消任务。

### Implementation for User Story 9

- [X] T025 [US9] Implement TaskExecutor GetTask/CancelTask in internal/executor/executor.go
- [X] T026 [US9] Implement GET /api/v1/tasks/{taskId} handler + response in internal/server/handler_task.go
- [X] T027 [US9] Implement DELETE /api/v1/tasks/{taskId} cancel flow in internal/server/handler_task.go
- [X] T028 [US9] Register GET/DELETE routes in internal/server/router.go

**Checkpoint**: User Story 9 should be independently functional

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Improvements that affect multiple user stories

- [X] T029 [P] Add structured logging fields (task_id, step_name, status) in internal/executor/*.go
- [X] T030 Update usage/config examples in specs/002-task-executor/quickstart.md
- [X] T031 Verify API contract alignment notes in specs/002-task-executor/contracts/api.yaml

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies - can start immediately
- **Foundational (Phase 2)**: Depends on Setup completion - BLOCKS all user stories
- **User Stories (Phase 3+)**: All depend on Foundational phase completion
- **Polish (Final Phase)**: Depends on all desired user stories being complete

### User Story Dependencies

- **US6 (P1)**: Can start after Foundational - no dependencies
- **US7 (P1)**: Can start after Foundational - no dependencies
- **US8 (P1)**: Depends on US7 execution flow (StepResult handling)
- **US8.5 (P1)**: Depends on US7 execution flow and step execution wiring
- **US9 (P3)**: Can start after Foundational, but benefits from US6 task submission flow

### Within Each User Story

- Core data types before execution logic
- Execution logic before HTTP handlers
- Handlers before router wiring

---

## Parallel Execution Examples per User Story

### US6

- T008 (queue) and T009 (worker pool) can be built in parallel

### US7

- T015 (step/result) and T016 (workflow registry) can be built in parallel

### US8

- T019 (async structures) can be built in parallel with other story tasks once US7 is complete

### US8.5

- T023 (parallel helper) can be built in parallel with US8 tasks

### US9

- T026 (GET handler) and T027 (DELETE handler) can be developed in parallel, then T028 routes

---

## Implementation Strategy

### MVP First (User Story 6 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (CRITICAL - blocks all stories)
3. Complete Phase 3: US6
4. Stop and validate US6 independently

### Incremental Delivery

1. Setup + Foundational
2. US6 → validate
3. US7 → validate
4. US8 → validate
5. US8.5 → validate
6. US9 → validate
7. Polish phase

### Parallel Team Strategy

After Foundational is complete:
- Developer A: US6
- Developer B: US7
- Developer C: US8/US8.5
- Developer D: US9
