# Research: HTTP 服务骨架

**Date**: 2026-01-22 | **Feature**: 001-http-server-skeleton

## Research Summary

本文档记录 HTTP 服务骨架的技术决策与最佳实践研究。

---

## Decision 1: HTTP 服务器实现

**Decision**: 使用 Go 标准库 `net/http`

**Rationale**:
- Constitution 明确禁止重量级 Web 框架（gin/echo）
- 标准库 `net/http` 完全满足需求：路由、中间件、优雅关闭
- Go 1.22+ 的 `http.ServeMux` 已支持方法路由（`GET /health`）
- 无外部依赖，减少供应链风险

**Alternatives Considered**:
- gin/echo: 功能丰富但违反 Constitution
- chi: 轻量但仍是额外依赖，标准库足够

---

## Decision 2: 配置管理

**Decision**: 使用 `knadh/koanf/v2`

**Rationale**:
- Constitution 指定使用 koanf
- 支持多源配置（文件、环境变量、命令行）
- 支持热重载（虽然本 feature 不需要）
- 轻量级，无 CGO 依赖

**Configuration Priority**: 命令行参数 > 环境变量 > 配置文件 > 默认值

---

## Decision 3: 日志方案

**Decision**: 使用 Go 标准库 `log/slog`

**Rationale**:
- Constitution 指定使用 slog
- Go 1.21+ 内置，无外部依赖
- 原生支持结构化日志
- 支持 JSON 输出格式

**Log Fields** (per Constitution):
- `time`: ISO8601 时间戳
- `level`: 日志级别
- `msg`: 日志消息
- `trace_id`: 请求追踪 ID
- `method`, `path`, `status`, `duration_ms`: 访问日志字段

---

## Decision 4: 优雅关闭实现

**Decision**: 使用 `http.Server.Shutdown()` + `os/signal`

**Rationale**:
- 标准库原生支持，无需额外依赖
- `Shutdown()` 等待进行中请求完成
- 配合 `context.WithTimeout` 控制关闭超时

**Implementation Pattern**:
```go
// 监听信号
sigCh := make(chan os.Signal, 1)
signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

// 收到信号后优雅关闭
<-sigCh
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
defer cancel()
server.Shutdown(ctx)
```

---

## Decision 5: Trace ID 生成

**Decision**: 使用 UUID v4 或接受客户端传入的 `X-Request-ID`

**Rationale**:
- UUID v4 足够唯一，性能可接受
- 支持透传客户端 ID 便于分布式追踪
- 限制最大长度 128 字符防止滥用

**Implementation**:
- 中间件检查 `X-Request-ID` 请求头
- 无则生成新 UUID
- 存入 context，响应头返回 `X-Request-ID`

---

## Decision 6: 部署打包

**Decision**: Shell 脚本 + 静态编译二进制

**Rationale**:
- Constitution 指定 Linux amd64 目标
- 静态编译无 CGO 依赖，可在任意 Linux 运行
- Shell 脚本简单可靠，无额外依赖

**Build Command**:
```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o bin/server ./cmd/server
```

**Package Contents**:
- `bin/server` - 可执行文件
- `config/config.yaml.template` - 配置模板
- `scripts/start.sh` - 启动脚本
- `scripts/stop.sh` - 停止脚本

---

## Best Practices Applied

### 1. Middleware Chain Pattern

中间件按顺序组织：
1. Recovery (最外层，捕获 panic)
2. TraceID (生成/传递追踪 ID)
3. AccessLog (记录访问日志)
4. Handler (业务逻辑)

### 2. Context Propagation

- trace_id 通过 context 传递
- 使用自定义 context key 类型避免冲突
- 所有日志调用从 context 获取 trace_id

### 3. Health Check Patterns

- `/health` (Liveness): 服务进程存活检查
- `/ready` (Readiness): 服务准备就绪检查
- 关闭期间 `/ready` 返回 503，`/health` 仍返回 200

### 4. Configuration Validation

- 启动时验证配置有效性
- 端口范围：1-65535
- 超时值：> 0

---

## References

- [Go net/http Server](https://pkg.go.dev/net/http#Server)
- [Go slog package](https://pkg.go.dev/log/slog)
- [koanf configuration](https://github.com/knadh/koanf)
- [Kubernetes Health Checks](https://kubernetes.io/docs/tasks/configure-pod-container/configure-liveness-readiness-startup-probes/)
