# Feature Specification: HTTP 服务骨架

**Feature Branch**: `001-http-server-skeleton`  
**Created**: 2026-01-21  
**Status**: Draft  
**Input**: User description: "创建一个可运行的 HTTP 服务基础框架，包含优雅关闭、健康检查和基础中间件，为后续功能模块提供载体"

## Clarifications

### Session 2026-01-22

- 本 Feature 无额外澄清事项

## User Scenarios & Testing *(mandatory)*

### User Story 1 - 服务启动与端口监听 (Priority: P1)

作为运维人员，我希望服务启动后能够监听指定端口，以便接收外部 HTTP 请求。

**Why this priority**: 这是服务能够运行的最基本前提，没有端口监听其他所有功能都无法使用。

**Independent Test**: 启动服务后，使用 `curl` 或 `telnet` 验证端口是否开放，确认服务正在监听。

**Acceptance Scenarios**:

1. **Given** 服务未启动，**When** 运行启动命令，**Then** 服务在配置的端口（默认 16642）开始监听
2. **Given** 配置了自定义端口 9000，**When** 启动服务，**Then** 服务在端口 9000 监听
3. **Given** 端口已被占用，**When** 尝试启动服务，**Then** 服务输出错误日志并退出（exit code 非 0）

---

### User Story 2 - 健康检查端点 (Priority: P1)

作为运维人员，我希望有健康检查端点，以便监控服务状态和配置负载均衡探针。

**Why this priority**: 健康检查是生产环境部署的必要条件，用于 K8s 存活探针和就绪探针。

**Independent Test**: 服务启动后访问 `/health` 端点，验证返回 200 状态码和正确的 JSON 响应。

**Acceptance Scenarios**:

1. **Given** 服务正常运行，**When** 访问 `GET /health`，**Then** 返回 HTTP 200，body 为 `{"status":"ok"}`
2. **Given** 服务正常运行，**When** 访问 `GET /ready`，**Then** 返回 HTTP 200，body 为 `{"status":"ready"}`
3. **Given** 服务正在关闭中，**When** 访问 `GET /ready`，**Then** 返回 HTTP 503（服务不可用）

---

### User Story 3 - 优雅关闭 (Priority: P1)

作为运维人员，我希望服务收到停止信号后能够优雅关闭，以便不丢失正在处理的请求。

**Why this priority**: 优雅关闭确保滚动更新时不会中断用户请求，是生产环境的基本要求。

**Independent Test**: 发送 SIGTERM 信号，验证服务等待进行中请求完成后再退出。

**Acceptance Scenarios**:

1. **Given** 服务正在处理请求，**When** 收到 SIGTERM，**Then** 停止接收新请求，等待进行中请求完成后退出
2. **Given** 服务空闲，**When** 收到 SIGTERM，**Then** 立即优雅关闭，输出日志 `server stopped`
3. **Given** 服务有长时间运行的请求，**When** 超过配置的关闭超时（默认 30s），**Then** 强制关闭并输出警告日志

---

### User Story 4 - 请求追踪 (Priority: P2)

作为开发人员，我希望每个请求都有唯一的 trace_id，以便排查问题时快速定位相关日志。

**Why this priority**: trace_id 是可观测性的基础，便于在分布式环境中追踪请求链路。

**Independent Test**: 发送请求并检查响应头和日志中是否包含一致的 trace_id。

**Acceptance Scenarios**:

1. **Given** 请求不携带 `X-Request-ID` 头，**When** 发送请求，**Then** 服务生成唯一 trace_id 并在响应头 `X-Request-ID` 中返回
2. **Given** 请求携带 `X-Request-ID: abc123`，**When** 发送请求，**Then** 服务使用 `abc123` 作为 trace_id
3. **Given** 任意请求，**When** 请求完成，**Then** 访问日志包含 trace_id 字段

---

### User Story 5 - 部署打包 (Priority: P2)

作为运维人员，我希望有编译和打包脚本，以便快速构建可部署的发布包。

**Why this priority**: 标准化的打包流程减少部署出错风险，提高交付效率。

**Independent Test**: 运行打包脚本，验证生成的部署包包含所有必要文件，且启动脚本可正常工作。

**Acceptance Scenarios**:

1. **Given** 源代码就绪，**When** 运行编译脚本，**Then** 生成可执行的二进制文件
2. **Given** 二进制文件已编译，**When** 运行打包脚本，**Then** 生成包含二进制、配置、启动/停止脚本的部署包
3. **Given** 部署包解压到目标机器，**When** 运行启动脚本，**Then** 服务正常启动
4. **Given** 服务正在运行，**When** 运行停止脚本，**Then** 服务优雅关闭

---

### Edge Cases

- 端口号超出有效范围（1-65535）时，服务启动失败并提示明确错误
- 配置文件不存在或格式错误时，服务使用默认配置并输出警告日志
- 关闭过程中收到第二个 SIGTERM 信号时，立即强制退出
- 请求头 `X-Request-ID` 值过长（超过 128 字符）时，截断或拒绝

## Requirements *(mandatory)*

### Functional Requirements

#### HTTP 服务

- **FR-001**: 服务 MUST 支持通过环境变量 `AI_REVIEW_PORT` 配置监听端口，默认 16642
- **FR-002**: 服务 MUST 提供 `GET /health` 端点返回服务健康状态
- **FR-003**: 服务 MUST 提供 `GET /ready` 端点返回服务就绪状态
- **FR-004**: 服务 MUST 在收到 SIGTERM/SIGINT 后优雅关闭
- **FR-005**: 服务 MUST 为每个请求生成或传递唯一的 trace_id
- **FR-006**: 服务 MUST 在每个响应头中返回 `X-Request-ID`
- **FR-007**: 服务 MUST 输出结构化 JSON 格式的访问日志
- **FR-008**: 访问日志 MUST 包含：trace_id、method、path、status、duration_ms
- **FR-009**: 服务 MUST 捕获 panic 并返回 500 错误，不崩溃

#### 部署打包

- **FR-010**: 项目 MUST 提供 `scripts/build.sh` 编译脚本
- **FR-011**: 项目 MUST 提供 `scripts/package.sh` 打包脚本
- **FR-012**: 部署包 MUST 包含：二进制文件、配置文件模板、启动脚本、停止脚本

### Key Entities

*详见 [data-model.md](./data-model.md)*

核心实体：Server, Config

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 服务启动到可接受请求的时间不超过 2 秒
- **SC-002**: 健康检查端点响应时间不超过 10 毫秒
- **SC-003**: 服务可同时处理至少 1000 个并发连接
- **SC-004**: 优雅关闭在无活动请求时 1 秒内完成
- **SC-005**: 编译脚本执行时间不超过 30 秒（冷编译）
- **SC-006**: 部署包大小不超过 20MB（不含外部依赖）

## Assumptions

- 使用 Go 标准库 `net/http`，不依赖第三方 Web 框架
- 使用 `slog` 进行结构化日志输出
- 配置优先级：命令行参数 > 环境变量 > 配置文件 > 默认值
- 部署目标为 Linux amd64 环境
- 启动/停止脚本使用 Bash 编写

