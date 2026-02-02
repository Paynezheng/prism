# Tasks: 004-git-provider

**Input**: Design documents from `/specs/004-git-provider/`
**Prerequisites**: plan.md ✅, spec.md ✅, research.md ✅, data-model.md ✅, contracts/ ✅

**Tests**: Not explicitly requested in spec - excluded from task list.

**Organization**: Tasks grouped by user story to enable independent implementation and testing.

## Format: `[ID] [P?] [Story?] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story (US1, US2, US3, US4)
- Include exact file paths in descriptions

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Project initialization, dependencies, and shared configuration

- [X] T001 Add go-gitlab and go-github dependencies in go.mod
- [X] T002 [P] Create git provider config structure in internal/gitprovider/config.go
- [X] T003 [P] Create webhook config structure in internal/webhook/config.go
- [X] T004 [P] Create git operations config structure in internal/git/config.go
- [X] T005 Extend config/config.yaml.template with gitlab, github, and git sections

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core infrastructure that MUST complete before ANY user story

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T006 [P] Create shared errors in internal/gitprovider/errors.go
- [X] T007 [P] Create shared errors in internal/webhook/errors.go
- [X] T008 [P] Create shared errors in internal/git/errors.go
- [X] T009 [P] Create Repository struct in internal/gitprovider/repository.go
- [X] T010 [P] Create MergeRequest struct in internal/gitprovider/merge_request.go
- [X] T011 [P] Create Comment struct in internal/gitprovider/comment.go
- [X] T012 Create GitProvider interface in internal/gitprovider/provider.go
- [X] T013 Create WebhookEvent struct in internal/webhook/event.go

**Checkpoint**: Foundation ready - user story implementation can now begin

---

## Phase 3: User Story 1 - Webhook 请求解析与任务触发 (Priority: P1) 🎯 MVP

**Goal**: Receive and parse GitLab/GitHub webhook requests, validate signatures, extract MR events

**Independent Test**: Send simulated GitLab MR webhook to `/webhook` endpoint, verify correct parsing and 200 response

### Implementation for User Story 1

- [X] T014 [P] [US1] Implement GitLab webhook secret validator in internal/webhook/validator.go
- [X] T015 [P] [US1] Implement GitLab MR event parser in internal/webhook/gitlab.go
- [X] T016 [US1] Implement webhook parser dispatcher in internal/webhook/parser.go
- [X] T017 [US1] Implement webhook HTTP handler in internal/server/handler_webhook.go
- [X] T018 [US1] Register /webhook route in internal/server/router.go
- [X] T019 [US1] Add structured logging for webhook events in handler_webhook.go

**Checkpoint**: User Story 1 complete - GitLab MR webhooks parsed and logged

---

## Phase 4: User Story 2 - 仓库代码拉取与本地 Git 操作 (Priority: P1)

**Goal**: Clone repositories and execute local git operations (diff, grep, fetch)

**Independent Test**: Configure valid access_token, verify clone to local dir, execute git diff between two commits

### Implementation for User Story 2

- [X] T020 [P] [US2] Implement git command executor in internal/git/client.go
- [X] T021 [P] [US2] Implement clone operation with token auth in internal/git/clone.go
- [X] T022 [US2] Implement fetch operation in internal/git/clone.go
- [X] T023 [P] [US2] Implement diff operation in internal/git/diff.go
- [X] T024 [P] [US2] Implement grep operation in internal/git/grep.go
- [X] T025 [P] [US2] Implement file read operation in internal/git/client.go
- [X] T026 [US2] Implement cleanup operation in internal/git/cleanup.go
- [X] T027 [US2] Add timeout support for clone/fetch operations in internal/git/client.go
- [X] T028 [US2] Add structured logging for git operations in internal/git/client.go

**Checkpoint**: User Story 2 complete - repositories cloned, diff/grep operational

---

## Phase 5: User Story 3 - MR/PR 评论发布与管理 (Priority: P2)

**Goal**: Publish, update, and delete MR comments via GitLab API; fetch MR details

**Independent Test**: Call comment publish API, verify comment created on MR; call delete, verify removed

### Implementation for User Story 3

- [X] T029 [US3] Implement GitLab provider with go-gitlab client in internal/gitprovider/gitlab.go
- [X] T030 [US3] Implement GetMergeRequest method in internal/gitprovider/gitlab.go
- [X] T031 [US3] Implement CreateComment method in internal/gitprovider/gitlab.go
- [X] T032 [US3] Implement UpdateComment method in internal/gitprovider/gitlab.go
- [X] T033 [US3] Implement DeleteComment method in internal/gitprovider/gitlab.go
- [X] T034 [US3] Add retry logic for API rate limits in internal/gitprovider/gitlab.go
- [X] T035 [US3] Add structured logging for GitLab API operations in internal/gitprovider/gitlab.go

**Checkpoint**: User Story 3 complete - GitLab comments publish/delete working

---

## Phase 6: User Story 4 - GitHub 平台支持 (Priority: P3)

**Goal**: Support GitHub platform with same interfaces for webhook parsing and API operations

**Independent Test**: Configure GitHub webhook, verify PR event parsed; configure GitHub token, verify PR comment created

### Implementation for User Story 4

- [X] T036 [P] [US4] Implement GitHub webhook HMAC-SHA256 validator in internal/webhook/validator.go
- [X] T037 [P] [US4] Implement GitHub PR event parser in internal/webhook/github.go
- [X] T038 [US4] Extend webhook parser dispatcher for GitHub in internal/webhook/parser.go
- [X] T039 [US4] Implement GitHub provider with go-github client in internal/gitprovider/github.go
- [X] T040 [US4] Implement GetPullRequest method in internal/gitprovider/github.go
- [X] T041 [US4] Implement CreateComment method in internal/gitprovider/github.go
- [X] T042 [US4] Implement DeleteComment method in internal/gitprovider/github.go
- [X] T043 [US4] Add structured logging for GitHub API operations in internal/gitprovider/github.go

**Checkpoint**: User Story 4 complete - GitHub webhooks and comments working

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Improvements that affect multiple user stories

- [X] T044 [P] Add provider factory function in internal/gitprovider/provider.go
- [X] T045 [P] Update config loader to parse git provider settings in internal/config/loader.go
- [X] T046 Validate quickstart.md scenarios work end-to-end
- [X] T047 Add usage examples to quickstart.md

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies - start immediately
- **Foundational (Phase 2)**: Depends on Setup - BLOCKS all user stories
- **User Stories (Phase 3-6)**: All depend on Foundational
  - US1 and US2 are both P1 - can proceed in parallel
  - US3 (P2) can start after Foundational, or wait for US1/US2
  - US4 (P3) can start after Foundational
- **Polish (Phase 7)**: Depends on US1-US3 at minimum

### User Story Dependencies

| Story | Priority | Can Start After | Dependencies on Other Stories |
|-------|----------|-----------------|-------------------------------|
| US1 (Webhook) | P1 | Phase 2 | None |
| US2 (Git Ops) | P1 | Phase 2 | None |
| US3 (Comments) | P2 | Phase 2 | None (shares structs with US1) |
| US4 (GitHub) | P3 | Phase 2 | Extends US1 + US3 patterns |

### Within Each User Story

- Core structures before implementations
- Implementations before integrations
- Logging/error handling as part of each task

### Parallel Opportunities

**Phase 1 (Setup)**:
```text
T002, T003, T004 can run in parallel (different config files)
```

**Phase 2 (Foundational)**:
```text
T006, T007, T008 can run in parallel (different error files)
T009, T010, T011 can run in parallel (different struct files)
```

**User Stories**:
```text
US1 and US2 can run in parallel (different modules: webhook vs git)
Within US2: T020, T021, T023, T024, T025 can run in parallel
Within US4: T036, T037 can run in parallel
```

---

## Implementation Strategy

### MVP First (US1 + US2)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational
3. Complete Phase 3: User Story 1 (Webhook parsing)
4. Complete Phase 4: User Story 2 (Git operations)
5. **STOP and VALIDATE**: Test webhook → clone → diff flow
6. Deploy/demo MVP

### Incremental Delivery

1. Setup + Foundational → Foundation ready
2. Add US1 (Webhook) → Test independently → Webhooks working
3. Add US2 (Git Ops) → Test independently → Clone/diff working
4. Add US3 (Comments) → Test independently → Comments working
5. Add US4 (GitHub) → Test independently → GitHub support
6. Polish → Production ready

---

## Summary

| Phase | Tasks | Parallel Tasks |
|-------|-------|----------------|
| Setup | 5 | 3 |
| Foundational | 8 | 7 |
| US1 (Webhook) | 6 | 2 |
| US2 (Git Ops) | 9 | 5 |
| US3 (Comments) | 7 | 0 |
| US4 (GitHub) | 8 | 2 |
| Polish | 4 | 2 |
| **Total** | **47** | **21** |

- Total tasks: 47
- Tasks per user story: US1=6, US2=9, US3=7, US4=8
- Parallel opportunities: 21 tasks marked [P]
- MVP scope: Phase 1 + Phase 2 + US1 + US2 (28 tasks)
