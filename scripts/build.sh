#!/bin/bash
# Build script for AI Code Review Service
# Builds a static binary for linux/amd64

set -e

# Configuration
OUTPUT_DIR="${OUTPUT_DIR:-bin}"
OUTPUT_NAME="${OUTPUT_NAME:-server}"
GOOS="${GOOS:-linux}"
GOARCH="${GOARCH:-amd64}"

# Get version from git if available
VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo "dev")}"
BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

# Create output directory
mkdir -p "${OUTPUT_DIR}"

# Build flags
LDFLAGS="-s -w"
LDFLAGS="${LDFLAGS} -X main.Version=${VERSION}"
LDFLAGS="${LDFLAGS} -X main.BuildTime=${BUILD_TIME}"

echo "Building ${OUTPUT_NAME} for ${GOOS}/${GOARCH}..."
echo "  Version: ${VERSION}"
echo "  Build time: ${BUILD_TIME}"

# Build
CGO_ENABLED=0 GOOS="${GOOS}" GOARCH="${GOARCH}" go build \
    -ldflags="${LDFLAGS}" \
    -o "${OUTPUT_DIR}/${OUTPUT_NAME}" \
    ./cmd/server

echo "Build complete: ${OUTPUT_DIR}/${OUTPUT_NAME}"

# Show binary info
if command -v file &> /dev/null; then
    file "${OUTPUT_DIR}/${OUTPUT_NAME}"
fi
