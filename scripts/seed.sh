#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

if command -v go >/dev/null 2>&1; then
  (cd server && go run ./cmd/seed)
else
  echo "go not found locally. The routes service seeds automatically on an empty database."
  echo "Reset demo data with: ./scripts/reset-demo.sh"
fi
