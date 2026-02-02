# Tasks: HTTP Server Skeleton

> Auto-generated from plan.md and spec.md

## Summary

- **Feature**: HTTP Server Skeleton - Go-based HTTP service foundation
- **Total Tasks**: 24
- **User Stories**: 5 (US1-US5)
- **P1 Stories**: US1, US2, US3 (MVP scope)
- **P2 Stories**: US4, US5

---

## Phase 1: Setup

> Initialize Go module and project structure

- [X] T001 Initialize Go module with `go mod init` in project root
- [X] T002 Create project directory structure per plan.md layout

---

## Phase 2: Foundational

> Shared infrastructure required by all user stories - MUST complete before stories

- [X] T003 [P] Create configuration types in internal/config/config.go
- [X] T004 [P] Implement configuration loader with koanf in internal/config/loader.go
- [X] T005 [P] Create structured logger wrapper in internal/pkg/logger/logger.go
- [X] T006 [P] Implement trace ID generator in internal/pkg/traceid/traceid.go

---

## Phase 3: User Story 1 - Port Listening (P1)

> **Goal**: Server binds to configurable port and accepts connections
>
> **Independent Test**: `curl http://localhost:16642/` returns connection (even if 404)
>
> **Requirements**: FR-001, FR-002

- [X] T007 [US1] Define Server struct and interface in internal/server/server.go
- [X] T008 [US1] Implement NewServer constructor in internal/server/server.go
- [X] T009 [US1] Create HTTP router with ServeMux in internal/server/router.go
- [X] T010 [US1] Implement Server.Start() method in internal/server/server.go
- [X] T011 [US1] Create main.go entry point in cmd/server/main.go

---

## Phase 4: User Story 2 - Health Check Endpoints (P1)

> **Goal**: /health and /ready endpoints return JSON status
>
> **Independent Test**: `curl http://localhost:16642/health` returns `{"status":"healthy"}`
>
> **Requirements**: FR-003, FR-004, FR-005

- [X] T012 [US2] Implement health handler in internal/server/handler_health.go
- [X] T013 [US2] Implement ready handler in internal/server/handler_health.go
- [X] T014 [US2] Register health endpoints in internal/server/router.go

---

## Phase 5: User Story 3 - Graceful Shutdown (P1)

> **Goal**: Server gracefully shuts down on SIGTERM/SIGINT with timeout
>
> **Independent Test**: `kill -TERM <pid>` → server logs shutdown, waits for in-flight requests
>
> **Requirements**: FR-006, FR-007

- [X] T015 [US3] Implement signal handler in cmd/server/main.go
- [X] T016 [US3] Add Server.Shutdown() method with context timeout in internal/server/server.go
- [X] T017 [US3] Add graceful shutdown logging in cmd/server/main.go

---

## Phase 6: User Story 4 - Request Tracing (P2)

> **Goal**: All requests have trace_id in logs and response headers
>
> **Independent Test**: `curl -v http://localhost:16642/health` shows X-Trace-ID header, logs contain trace_id
>
> **Requirements**: FR-008, FR-009, FR-010

- [X] T018 [US4] Create trace ID middleware in internal/server/middleware.go
- [X] T019 [US4] Inject trace_id into request context in internal/server/middleware.go
- [X] T020 [US4] Add X-Trace-ID response header in internal/server/middleware.go
- [X] T021 [US4] Register trace middleware in router chain in internal/server/router.go

---

## Phase 7: User Story 5 - Deployment Readiness (P2)

> **Goal**: Binary builds for linux/amd64, packaged for deployment
>
> **Independent Test**: `./scripts/build.sh && file ./bin/server` shows Linux ELF binary
>
> **Requirements**: FR-011, FR-012

- [X] T022 [P] [US5] Create build script for linux/amd64 in scripts/build.sh
- [X] T023 [P] [US5] Create packaging script in scripts/package.sh
- [X] T024 [US5] Create deployment documentation in scripts/deploy/README.md

---

## Phase 8: Polish & Cross-Cutting

> Final cleanup and documentation

- [X] T025 Add README.md with usage instructions in project root
- [X] T026 Add LICENSE file in project root
- [X] T027 Verify all slog calls include structured fields

---

## Dependencies

```text
Phase 1 (Setup)
    ↓
Phase 2 (Foundational) ← CRITICAL: Must complete before any user story
    ↓
┌───────────────────────────────────────────────┐
│  Phase 3 (US1) → Phase 4 (US2) → Phase 5 (US3) │  ← P1 Stories (MVP)
└───────────────────────────────────────────────┘
    ↓
┌─────────────────────────────────┐
│  Phase 6 (US4)  |  Phase 7 (US5) │  ← P2 Stories (can run in parallel)
└─────────────────────────────────┘
    ↓
Phase 8 (Polish)
```

### Story Dependencies

| Story | Depends On | Notes |
|-------|------------|-------|
| US1 | Foundational | Server core requires config, logger |
| US2 | US1 | Health handlers need running server |
| US3 | US1 | Shutdown requires server lifecycle |
| US4 | US1 | Middleware needs router |
| US5 | US1 | Build needs compilable server |

---

## Parallel Execution Examples

### Within Phase 2 (Foundational)

```bash
# All [P] tasks can run in parallel (different files):
T003: internal/config/config.go
T004: internal/config/loader.go
T005: internal/pkg/logger/logger.go
T006: internal/pkg/traceid/traceid.go
```

### Within Phase 6 + 7 (P2 Stories)

```bash
# US4 and US5 are independent - different files:
Developer A: T018-T021 (US4 - tracing)
Developer B: T022-T024 (US5 - deployment)
```

---

## Implementation Strategy

### MVP First (P1 Stories: US1 + US2 + US3)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (CRITICAL - blocks all stories)
3. Complete Phase 3: US1 - Port Listening
4. Complete Phase 4: US2 - Health Check
5. Complete Phase 5: US3 - Graceful Shutdown
6. **STOP and VALIDATE**: Server starts, health endpoints work, graceful shutdown works
7. Deploy/demo if ready (this is MVP!)

### Incremental Delivery

1. Setup + Foundational → Foundation ready
2. Add US1 (Port Listening) → Server accepts connections
3. Add US2 (Health Check) → Health endpoints respond
4. Add US3 (Graceful Shutdown) → Production-ready shutdown → **MVP Complete!**
5. Add US4 (Request Tracing) → Observability enhanced
6. Add US5 (Deployment) → Build/package scripts ready
7. Polish → Documentation complete

---

## Task Summary by User Story

| Story | Task IDs | Task Count | Priority |
|-------|----------|------------|----------|
| Setup | T001-T002 | 2 | - |
| Foundational | T003-T006 | 4 | - |
| US1 | T007-T011 | 5 | P1 |
| US2 | T012-T014 | 3 | P1 |
| US3 | T015-T017 | 3 | P1 |
| US4 | T018-T021 | 4 | P2 |
| US5 | T022-T024 | 3 | P2 |
| Polish | T025-T027 | 3 | - |
| **Total** | - | **27** | - |

---

## Notes

- [P] tasks = different files, no dependencies on incomplete tasks in same phase
- [US#] label maps task to specific user story for traceability
- Each user story is independently testable once its dependencies are met
- Commit after each task or logical group
- MVP scope: US1 + US2 + US3 (P1 stories) - a working server with health checks and graceful shutdown
