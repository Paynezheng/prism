# Data Model: HTTP 服务骨架

**Date**: 2026-01-22 | **Feature**: 001-http-server-skeleton

## Core Entities

### 1. Config

服务配置结构。

```go
type Config struct {
    Server ServerConfig `koanf:"server"`
    Log    LogConfig    `koanf:"log"`
}

type ServerConfig struct {
    Host            string        `koanf:"host"`              // 监听地址，默认 0.0.0.0
    Port            int           `koanf:"port"`              // 监听端口，默认 16642
    ReadTimeout     time.Duration `koanf:"read_timeout"`      // 读超时，默认 30s
    WriteTimeout    time.Duration `koanf:"write_timeout"`     // 写超时，默认 30s
    ShutdownTimeout time.Duration `koanf:"shutdown_timeout"`  // 关闭超时，默认 30s
}

type LogConfig struct {
    Level  string `koanf:"level"`   // 日志级别，默认 info
    Format string `koanf:"format"`  // 日志格式，默认 json
}
```

### 2. Server

HTTP 服务器封装。

```go
type Server struct {
    httpServer *http.Server
    config     *ServerConfig
    logger     *slog.Logger
    router     http.Handler
    shutdownCh chan struct{}
    isClosing  atomic.Bool
}
```

**Methods**:
```go
// NewServer 创建新的 HTTP 服务器
func NewServer(config *ServerConfig, logger *slog.Logger) *Server

// Start 启动服务器（阻塞直到关闭）
func (s *Server) Start() error

// Shutdown 优雅关闭服务器
func (s *Server) Shutdown(ctx context.Context) error

// IsClosing 检查服务器是否正在关闭
func (s *Server) IsClosing() bool
```

### 3. HealthResponse

健康检查响应结构。

```go
type HealthResponse struct {
    Status    string            `json:"status"`              // "ok" or "error"
    Timestamp time.Time         `json:"timestamp"`           // 检查时间
    Version   string            `json:"version,omitempty"`   // 服务版本
    Details   map[string]string `json:"details,omitempty"`   // 额外详情
}
```

### 4. ReadyResponse

就绪检查响应结构。

```go
type ReadyResponse struct {
    Status string `json:"status"` // "ready" or "not_ready"
}
```

## Entity Relationships

```
┌─────────────────────────────────────────────────────────────────┐
│                          Config                                 │
│  - Server ServerConfig                                          │
│  - Log LogConfig                                                │
└─────────────────────────────────────────────────────────────────┘
                              │
                              │ used by
                              ▼
┌─────────────────────────────────────────────────────────────────┐
│                          Server                                 │
│  - httpServer *http.Server                                      │
│  - config *ServerConfig                                         │
│  - logger *slog.Logger                                          │
│  - router http.Handler                                          │
│  - shutdownCh chan struct{}                                     │
│  - isClosing atomic.Bool                                        │
└─────────────────────────────────────────────────────────────────┘
                              │
                              │ returns
                              ▼
              ┌───────────────────────────────────┐
              │  HealthResponse / ReadyResponse   │
              └───────────────────────────────────┘
```

## Validation Summary

| Entity | Field | Rule |
|--------|-------|------|
| Config.Server | Port | 1-65535 |
| Config.Server | ReadTimeout | > 0 |
| Config.Server | WriteTimeout | > 0 |
| Config.Server | ShutdownTimeout | > 0 |
| Config.Log | Level | debug/info/warn/error |
| Config.Log | Format | json/text |
