# AI Code Review Service

A lightweight HTTP server skeleton for the AI Code Review service, built with Go standard library.

## Features

- ✅ HTTP server with configurable port and timeouts
- ✅ Health check endpoints (`/health`, `/ready`)
- ✅ Graceful shutdown with SIGTERM/SIGINT handling
- ✅ Request tracing with X-Request-ID header
- ✅ Structured JSON logging with slog
- ✅ Configuration via file and environment variables
- ✅ Static binary for linux/amd64

## Quick Start

### Prerequisites

- Go 1.22+

### Build & Run

```bash
# Build
./scripts/build.sh

# Create config
cp config/config.yaml.template config/config.yaml

# Run
./bin/server -config config/config.yaml
```

### Verify

```bash
# Health check
curl http://localhost:16642/health

# Readiness check
curl http://localhost:16642/ready

# With verbose output to see X-Request-ID
curl -v http://localhost:16642/health
```

## Configuration

### Config File

```yaml
server:
  host: "0.0.0.0"
  port: 16642
  read_timeout: 30s
  write_timeout: 30s
  shutdown_timeout: 30s

log:
  level: info     # debug, info, warn, error
  format: json    # json, text
```

### Environment Variables

Override any config value with environment variables:

```bash
export AI_REVIEW_SERVER_PORT=8080
export AI_REVIEW_LOG_LEVEL=debug
```

## API Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/health` | GET | Liveness probe - always returns 200 |
| `/ready` | GET | Readiness probe - returns 503 during shutdown |

## Project Structure

```
.
├── cmd/server/          # Application entry point
├── internal/
│   ├── server/          # HTTP server implementation
│   ├── config/          # Configuration management
│   └── pkg/             # Shared utilities (logger, traceid)
├── scripts/             # Build and deployment scripts
├── config/              # Configuration files
└── specs/               # Feature specifications
```

## Development

```bash
# Run tests
go test ./...

# Run with hot reload (requires air)
air

# Build for different platform
GOOS=darwin GOARCH=arm64 ./scripts/build.sh
```

## Deployment

See [scripts/deploy/README.md](scripts/deploy/README.md) for deployment instructions.

## License

MIT License - see [LICENSE](LICENSE) for details.
