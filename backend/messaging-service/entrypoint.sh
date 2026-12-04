#!/bin/sh
set -e

mkdir -p /app/uploads /app/data
chown -R appuser:appuser /app/uploads /app/data 2>/dev/null || true
chmod 777 /app/uploads 2>/dev/null || true
chmod 700 /app/data 2>/dev/null || true

exec su-exec appuser "$@"
