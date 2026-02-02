#!/bin/bash
# Stop script for AI Code Review Service

set -e

# Get script directory and determine APP_DIR
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

# If script is in scripts/ subdirectory, go up one level
if [ "$(basename "${SCRIPT_DIR}")" = "scripts" ]; then
    DEFAULT_APP_DIR="$(dirname "${SCRIPT_DIR}")"
else
    DEFAULT_APP_DIR="${SCRIPT_DIR}"
fi

# Configuration
APP_NAME="ai-review"
APP_DIR="${APP_DIR:-${DEFAULT_APP_DIR}}"
PID_FILE="${PID_FILE:-${APP_DIR}/${APP_NAME}.pid}"
SHUTDOWN_TIMEOUT="${SHUTDOWN_TIMEOUT:-30}"

if [ ! -f "${PID_FILE}" ]; then
    echo "${APP_NAME} is not running (no PID file)"
    exit 0
fi

PID=$(cat "${PID_FILE}")

if ! kill -0 "${PID}" 2>/dev/null; then
    echo "${APP_NAME} is not running (stale PID file)"
    rm -f "${PID_FILE}"
    exit 0
fi

echo "Stopping ${APP_NAME} (PID: ${PID})..."

# Send SIGTERM for graceful shutdown
kill -TERM "${PID}"

# Wait for process to exit
TIMEOUT="${SHUTDOWN_TIMEOUT}"
while [ "${TIMEOUT}" -gt 0 ]; do
    if ! kill -0 "${PID}" 2>/dev/null; then
        echo "${APP_NAME} stopped gracefully"
        rm -f "${PID_FILE}"
        exit 0
    fi
    sleep 1
    TIMEOUT=$((TIMEOUT - 1))
done

# Force kill if still running
echo "Timeout waiting for graceful shutdown, forcing..."
kill -KILL "${PID}" 2>/dev/null || true
rm -f "${PID_FILE}"
echo "${APP_NAME} stopped (forced)"
