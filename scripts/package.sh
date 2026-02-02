#!/bin/bash
# Package script for AI Code Review Service
# Creates a deployment-ready tarball

set -e

# Configuration
VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo "dev")}"
PACKAGE_NAME="ai-review-v2-${VERSION}"
DIST_DIR="${DIST_DIR:-dist}"
BIN_DIR="${BIN_DIR:-bin}"

echo "Packaging ${PACKAGE_NAME}..."

# Create distribution directory
rm -rf "${DIST_DIR}/${PACKAGE_NAME}"
mkdir -p "${DIST_DIR}/${PACKAGE_NAME}"

# Build if binary doesn't exist
if [ ! -f "${BIN_DIR}/server" ]; then
    echo "Binary not found, building..."
    ./scripts/build.sh
fi

# Copy binary
cp "${BIN_DIR}/server" "${DIST_DIR}/${PACKAGE_NAME}/"

# Copy deployment scripts
mkdir -p "${DIST_DIR}/${PACKAGE_NAME}/scripts"
cp scripts/deploy/*.sh "${DIST_DIR}/${PACKAGE_NAME}/scripts/" 2>/dev/null || true

# Copy config template
mkdir -p "${DIST_DIR}/${PACKAGE_NAME}/config"
if [ -f "config/config.yaml.template" ]; then
    cp config/config.yaml.template "${DIST_DIR}/${PACKAGE_NAME}/config/"
elif [ -f "config/config.yaml" ]; then
    cp config/config.yaml "${DIST_DIR}/${PACKAGE_NAME}/config/config.yaml.template"
fi

# Create tarball
cd "${DIST_DIR}"
tar -czf "${PACKAGE_NAME}.tar.gz" "${PACKAGE_NAME}"
rm -rf "${PACKAGE_NAME}"

echo "Package created: ${DIST_DIR}/${PACKAGE_NAME}.tar.gz"

# Show package size
ls -lh "${PACKAGE_NAME}.tar.gz"
