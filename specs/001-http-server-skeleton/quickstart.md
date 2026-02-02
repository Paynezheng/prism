# Quickstart: HTTP 服务骨架

**Date**: 2026-01-22 | **Feature**: 001-http-server-skeleton

## Prerequisites

- Go 1.22+ installed
- Linux/macOS environment (Windows WSL2 also works)

## Quick Setup

### 1. Clone and Enter Project

```bash
cd /path/to/ai-review-v2
git checkout 001-http-server-skeleton
```

### 2. Install Dependencies

```bash
go mod tidy
```

### 3. Create Configuration

```bash
mkdir -p config
cat > config/config.yaml << 'EOF'
server:
  host: "0.0.0.0"
  port: 16642
  read_timeout: 30s
  write_timeout: 30s
  shutdown_timeout: 30s

log:
  level: info
  format: json
EOF
```

### 4. Run the Server

```bash
# Development mode
go run ./cmd/server

# Or build and run
go build -o bin/server ./cmd/server
./bin/server
```

### 5. Verify Health Check

```bash
curl -i http://localhost:16642/health
```

Expected response:
```
HTTP/1.1 200 OK
Content-Type: application/json
X-Request-ID: <generated-uuid>

{"status":"ok","timestamp":"2026-01-22T10:30:00Z"}
```

### 6. Verify Ready Check

```bash
curl -i http://localhost:16642/ready
```

Expected response:
```
HTTP/1.1 200 OK
Content-Type: application/json
X-Request-ID: <generated-uuid>

{"status":"ready"}
```

## Configuration Reference

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| `server.host` | string | `0.0.0.0` | Listen address |
| `server.port` | int | `16642` | Listen port |
| `server.read_timeout` | duration | `30s` | HTTP read timeout |
| `server.write_timeout` | duration | `30s` | HTTP write timeout |
| `server.shutdown_timeout` | duration | `30s` | Graceful shutdown timeout |
| `log.level` | string | `info` | Log level (debug/info/warn/error) |
| `log.format` | string | `json` | Log format (json/text) |

### Environment Variable Override

All config keys can be overridden via environment variables:

```bash
export AI_REVIEW_PORT=9090
export AI_REVIEW_LOG_LEVEL=debug
```

## Development

### Run Tests

```bash
# Unit tests
go test ./...

# With coverage
go test -cover ./...

# Integration tests
go test ./tests/integration/...
```

### Build for Production

```bash
# Build static binary
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o bin/server ./cmd/server

# Package for deployment
./scripts/package.sh
```

### Directory Structure

```
.
├── cmd/server/           # Entry point
├── internal/
│   ├── server/          # HTTP server
│   ├── config/          # Configuration
│   └── pkg/             # Shared utilities
├── config/              # Config files
├── scripts/             # Build/deploy scripts
└── tests/               # Test files
```

## Graceful Shutdown

Send SIGTERM to gracefully stop the server:

```bash
# Find process
pgrep -f "bin/server"

# Send SIGTERM
kill -TERM <pid>
```

Or use the stop script:

```bash
./scripts/deploy/stop.sh
```

## Troubleshooting

### Port Already in Use

```bash
# Find process using port 16642
lsof -i :16642

# Or use a different port
AI_REVIEW_PORT=9090 ./bin/server
```

### Check Logs

Logs are output to stdout in JSON format:

```json
{"time":"2026-01-22T10:30:00Z","level":"INFO","msg":"server started","port":16642}
{"time":"2026-01-22T10:30:01Z","level":"INFO","msg":"request","trace_id":"abc123","method":"GET","path":"/health","status":200,"duration_ms":1}
```

## API Endpoints

| Method | Path | Description |
|--------|------|-------------|
| GET | `/health` | Liveness check - returns service health status |
| GET | `/ready` | Readiness check - returns service readiness (503 during shutdown) |
