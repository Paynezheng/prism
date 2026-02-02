# ai-review-v2 Development Guidelines

Auto-generated from all feature plans. Last updated: 2026-01-22

## Active Technologies
- Go 1.22+ + 标准库 `net/http`, `log/slog`, `context`, `os/signal`; 外部依赖 `knadh/koanf/v2`（配置管理） (001-http-server-skeleton)
- 无数据库 (001-http-server-skeleton)
- Go 1.22+ + 标准库 `net/http`、`encoding/json`、`slog`；复用现有 `internal/executor` AsyncCall 机制 (003-llm-client)
- 本地日志文件 `log/llm-usage.log`（无数据库） (003-llm-client)
- Go 1.22+ + xanzy/go-gitlab, google/go-github/v60 (004-git-provider)
- 本地文件系统（Clone 目录 + 临时文件） (004-git-provider)

- Go 1.22+ + 标准库 `net/http`, `log/slog`, `context`, `sync`; 外部依赖 `knadh/koanf/v2`（配置管理） (001-http-server-skeleton)

## Project Structure

```text
src/
tests/
```

## Commands

# Add commands for Go 1.22+

## Code Style

Go 1.22+: Follow standard conventions

## Recent Changes
- 004-git-provider: Added Go 1.22+ + xanzy/go-gitlab, google/go-github/v60
- 003-llm-client: Added Go 1.22+ + 标准库 `net/http`、`encoding/json`、`slog`；复用现有 `internal/executor` AsyncCall 机制
- 001-http-server-skeleton: Added [if applicable, e.g., PostgreSQL, CoreData, files or N/A]


<!-- MANUAL ADDITIONS START -->
<!-- MANUAL ADDITIONS END -->
