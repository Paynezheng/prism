---

description: "Task list for LLM Client implementation"
---

# Tasks: LLM Client

**Input**: Design documents from /specs/003-llm-client/
**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/

**Tests**: Not requested in spec.md; no test tasks included.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: [ID] [P?] [Story] Description

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project initialization and basic structure

- [X] T001 Create internal/llm package skeleton files in internal/llm/{client.go,provider.go,openai.go,request.go,response.go,errors.go,config.go,logger.go,stats.go,retry.go}
- [X] T002 Add LLM configuration block to config/config.yaml.template
- [X] T003 Wire LLMConfig into app config loading in internal/config/config.go and internal/config/loader.go

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core infrastructure that MUST be complete before ANY user story can be implemented

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T004 [P] Implement ProviderConfig and LLMConfig structs in internal/llm/config.go
- [X] T005 [P] Implement LLMRequest and Message structs in internal/llm/request.go
- [X] T006 [P] Implement LLMResponse and TokenUsage structs in internal/llm/response.go
- [X] T007 [P] Implement LLMError types and helpers in internal/llm/errors.go
- [X] T008 [P] Implement dedicated LLM logger creation in internal/llm/logger.go
- [X] T009 [P] Implement retry policy (exponential backoff, retryable codes) in internal/llm/retry.go
- [X] T010 Implement token stats tracker and periodic flush in internal/llm/stats.go

**Checkpoint**: Foundation ready - user story implementation can now begin in parallel

---

## Phase 3: User Story 1 - 同步调用 LLM 获取即时响应 (Priority: P1) 🎯 MVP

**Goal**: Provide synchronous LLM completion with structured errors, logging, and token usage.

**Independent Test**: Call the sync API with a single prompt and verify a text response is returned; verify timeout and structured error on failure.

### Implementation for User Story 1

- [X] T011 [P] [US1] Define LLMProvider interface in internal/llm/provider.go
- [X] T012 [P] [US1] Implement OpenAI request/response mapping and HTTP call in internal/llm/openai.go
- [X] T013 [US1] Implement LLMClient constructor and Complete() sync flow in internal/llm/client.go
- [X] T014 [US1] Add usage logging + stats update in internal/llm/client.go and internal/llm/logger.go
- [X] T015 [US1] Map HTTP errors to LLMError with retryable flags in internal/llm/openai.go and internal/llm/errors.go

**Checkpoint**: User Story 1 should be fully functional and testable independently

---

## Phase 4: User Story 2 - 异步调用 LLM 不阻塞工作流 (Priority: P1)

**Goal**: Provide AsyncCall helper to integrate LLM calls with executor workflow waiting/resume.

**Independent Test**: Submit an async call and verify the task enters waiting state and resumes with stored result.

### Implementation for User Story 2

- [X] T016 [US2] Implement NewAsyncCall helper wrapping LLMClient.Complete in internal/llm/client.go
- [X] T017 [US2] Define async result key convention helper in internal/llm/client.go

**Checkpoint**: User Story 2 should be independently functional after Foundational + US1

---

## Phase 5: User Story 3 - 支持多个 LLM 提供商 (Priority: P2)

**Goal**: Support multiple providers with selection by name and default provider fallback.

**Independent Test**: Configure two providers and verify calls route to the specified provider; invalid provider returns not-found error.

### Implementation for User Story 3

- [X] T018 [US3] Implement provider registry and selection logic in internal/llm/client.go
- [X] T019 [US3] Validate provider config and return not-found errors in internal/llm/client.go and internal/llm/errors.go

**Checkpoint**: User Story 3 should be independently functional

---

## Phase 6: User Story 4 - 支持流式响应 (Priority: P3)

**Goal**: Provide streaming response handling with per-chunk callbacks.

**Independent Test**: Call streaming API and verify incremental chunks are received; network error returns partial data + error.

### Implementation for User Story 4

- [X] T020 [US4] Extend provider interface for streaming callbacks in internal/llm/provider.go
- [X] T021 [US4] Implement OpenAI streaming handling (include_usage) in internal/llm/openai.go
- [X] T022 [US4] Expose client Stream() API using provider streaming in internal/llm/client.go

**Checkpoint**: All user stories should now be independently functional

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Improvements that affect multiple user stories

- [X] T023 [P] Align quickstart config sample with template in specs/003-llm-client/quickstart.md and config/config.yaml.template
- [X] T024 [P] Run quickstart.md validation steps in specs/003-llm-client/quickstart.md

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies - can start immediately
- **Foundational (Phase 2)**: Depends on Setup completion - BLOCKS all user stories
- **User Stories (Phase 3+)**: All depend on Foundational phase completion
  - User stories can then proceed in parallel (if staffed)
  - Or sequentially in priority order (P1 → P2 → P3)
- **Polish (Final Phase)**: Depends on all desired user stories being complete

### User Story Dependencies

- **User Story 1 (P1)**: Can start after Foundational - no dependencies on other stories
- **User Story 2 (P1)**: Can start after Foundational - requires US1 for Complete() implementation
- **User Story 3 (P2)**: Can start after Foundational - independent of US1/US2 but reuses client
- **User Story 4 (P3)**: Can start after Foundational - depends on provider interface from US1/US3

### Parallel Opportunities

- Phase 2 tasks marked [P] can run in parallel
- After Phase 2 completes, US1, US2, US3, US4 can be worked on in parallel if staffed
- Within US1, T011 and T012 can be parallelized

---

## Parallel Example: User Story 1

- Task: "T011 Define LLMProvider interface in internal/llm/provider.go"
- Task: "T012 Implement OpenAI request/response mapping and HTTP call in internal/llm/openai.go"

---

## Parallel Example: User Story 4

- Task: "T020 Extend provider interface for streaming callbacks in internal/llm/provider.go"
- Task: "T021 Implement OpenAI streaming handling (include_usage) in internal/llm/openai.go"

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (CRITICAL)
3. Complete Phase 3: User Story 1
4. **STOP and VALIDATE**: Test User Story 1 independently

### Incremental Delivery

1. Complete Setup + Foundational → Foundation ready
2. Add User Story 1 → Test independently → Demo MVP
3. Add User Story 2 → Test independently → Demo async workflows
4. Add User Story 3 → Test independently → Demo multi-provider selection
5. Add User Story 4 → Test independently → Demo streaming

---

## Notes

- [P] tasks = different files, no dependencies
- [Story] label maps task to specific user story for traceability
- Each user story should be independently completable and testable
- Avoid vague tasks; each task includes file paths
