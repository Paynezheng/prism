#!/bin/bash
# Start script for AI Code Review Service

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
CONFIG_FILE="${CONFIG_FILE:-${APP_DIR}/config/config.yaml}"
PID_FILE="${PID_FILE:-${APP_DIR}/${APP_NAME}.pid}"
LOG_DIR="${APP_DIR}/log"
LOG_FILE="${LOG_FILE:-${LOG_DIR}/${APP_NAME}.log}"

# Create log directory if needed
mkdir -p "${LOG_DIR}"

# Check if already running
if [ -f "${PID_FILE}" ]; then
    PID=$(cat "${PID_FILE}")
    if kill -0 "${PID}" 2>/dev/null; then
        echo "${APP_NAME} is already running (PID: ${PID})"
        exit 1
    fi
    rm -f "${PID_FILE}"
fi

# Start the service
echo "Starting ${APP_NAME}..."

# Find server binary (check bin/ subdirectory for development, or current dir for deployment)
if [ -x "${APP_DIR}/bin/server" ]; then
    SERVER_BIN="${APP_DIR}/bin/server"
elif [ -x "${APP_DIR}/server" ]; then
    SERVER_BIN="${APP_DIR}/server"
else
    echo "Error: server binary not found in ${APP_DIR}"
    exit 1
fi

nohup "${SERVER_BIN}" -config "${CONFIG_FILE}" >> "${LOG_FILE}" 2>&1 &
PID=$!

echo "${PID}" > "${PID_FILE}"
echo "${APP_NAME} started (PID: ${PID})"
