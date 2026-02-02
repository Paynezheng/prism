#!/bin/bash
# Check script for AI Code Review Service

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
LOG_DIR="${APP_DIR}/log"
LOG_FILE="${LOG_FILE:-${LOG_DIR}/${APP_NAME}.log}"
HEALTH_URL="${HEALTH_URL:-http://localhost:16642/health}"

echo "=== ${APP_NAME} Status Check ==="
echo ""

# Check PID file
if [ ! -f "${PID_FILE}" ]; then
    echo "❌ Status: NOT RUNNING (no PID file)"
    exit 1
fi

PID=$(cat "${PID_FILE}")

# Check if process is running
if ! kill -0 "${PID}" 2>/dev/null; then
    echo "❌ Status: NOT RUNNING (stale PID file, PID: ${PID})"
    exit 1
fi

echo "✅ Process: Running (PID: ${PID})"

# Check process details
echo ""
echo "--- Process Info ---"
ps -p "${PID}" -o pid,user,%cpu,%mem,vsz,rss,etime,args --no-headers 2>/dev/null || echo "  Unable to get process info"

# Check health endpoint
echo ""
echo "--- Health Check ---"
if command -v curl &> /dev/null; then
    HTTP_CODE=$(curl -s -o /dev/null -w "%{http_code}" "${HEALTH_URL}" --connect-timeout 3 2>/dev/null || echo "000")
    if [ "${HTTP_CODE}" = "200" ]; then
        HEALTH_RESPONSE=$(curl -s "${HEALTH_URL}" 2>/dev/null)
        echo "✅ Health: OK (HTTP ${HTTP_CODE})"
        echo "   Response: ${HEALTH_RESPONSE}"
    elif [ "${HTTP_CODE}" = "000" ]; then
        echo "❌ Health: Connection failed"
    else
        echo "⚠️  Health: HTTP ${HTTP_CODE}"
    fi
else
    echo "⚠️  curl not installed, skipping health check"
fi

# Check ready endpoint
echo ""
echo "--- Ready Check ---"
READY_URL="${HEALTH_URL/health/ready}"
if command -v curl &> /dev/null; then
    HTTP_CODE=$(curl -s -o /dev/null -w "%{http_code}" "${READY_URL}" --connect-timeout 3 2>/dev/null || echo "000")
    if [ "${HTTP_CODE}" = "200" ]; then
        READY_RESPONSE=$(curl -s "${READY_URL}" 2>/dev/null)
        echo "✅ Ready: OK (HTTP ${HTTP_CODE})"
        echo "   Response: ${READY_RESPONSE}"
    elif [ "${HTTP_CODE}" = "000" ]; then
        echo "❌ Ready: Connection failed"
    else
        echo "⚠️  Ready: HTTP ${HTTP_CODE}"
    fi
fi

# Check log file
echo ""
echo "--- Log File ---"
if [ -f "${LOG_FILE}" ]; then
    LOG_SIZE=$(du -h "${LOG_FILE}" 2>/dev/null | cut -f1)
    LOG_LINES=$(wc -l < "${LOG_FILE}" 2>/dev/null)
    echo "✅ Log: ${LOG_FILE}"
    echo "   Size: ${LOG_SIZE}, Lines: ${LOG_LINES}"
    echo ""
    echo "--- Last 5 Log Lines ---"
    tail -5 "${LOG_FILE}" 2>/dev/null | head -5
else
    echo "⚠️  Log file not found: ${LOG_FILE}"
fi

echo ""
echo "=== Check Complete ==="
