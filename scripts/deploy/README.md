# Deployment Guide

## Prerequisites

- Linux amd64 system
- Write access to `/opt/ai-review` (or configured app directory)
- Write access to `/var/run` and `/var/log` (for PID and logs)

## Quick Deployment

### 1. Extract Package

```bash
tar -xzf ai-review-v2-*.tar.gz -C /opt
mv /opt/ai-review-v2-* /opt/ai-review
```

### 2. Configure

```bash
cp /opt/ai-review/config/config.yaml.template /opt/ai-review/config/config.yaml
# Edit config as needed
vim /opt/ai-review/config/config.yaml
```

### 3. Start Service

```bash
/opt/ai-review/scripts/start.sh
```

### 4. Verify

```bash
curl http://localhost:16642/health
```

## Environment Variables

Override configuration via environment variables:

| Variable | Description | Default |
|----------|-------------|---------|
| `AI_REVIEW_SERVER_PORT` | Server port | 16642 |
| `AI_REVIEW_SERVER_HOST` | Listen address | 0.0.0.0 |
| `AI_REVIEW_LOG_LEVEL` | Log level | info |
| `AI_REVIEW_LOG_FORMAT` | Log format | json |

## Systemd Service (Optional)

Create `/etc/systemd/system/ai-review.service`:

```ini
[Unit]
Description=AI Code Review Service
After=network.target

[Service]
Type=simple
User=ai-review
Group=ai-review
WorkingDirectory=/opt/ai-review
ExecStart=/opt/ai-review/server -config /opt/ai-review/config/config.yaml
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

Enable and start:

```bash
systemctl enable ai-review
systemctl start ai-review
```

## Health Checks

- **Liveness**: `GET /health` - Returns 200 if process is running
- **Readiness**: `GET /ready` - Returns 200 if ready, 503 during shutdown

## Logs

Default log location: `/var/log/ai-review/ai-review.log`

Log format is JSON by default for easy parsing by log aggregators.

## Graceful Shutdown

Send SIGTERM to trigger graceful shutdown:

```bash
/opt/ai-review/scripts/stop.sh
# or
kill -TERM $(cat /var/run/ai-review.pid)
```

The server will:
1. Stop accepting new connections
2. Return 503 on `/ready` endpoint
3. Wait for in-flight requests to complete (up to shutdown timeout)
4. Exit cleanly
