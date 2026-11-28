#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

echo "== lint =="
bun run lint

echo "== client typecheck =="
bun run --cwd client check

echo "== client build =="
bun run --cwd client build

echo "== go =="
if command -v go >/dev/null 2>&1; then
  (cd server && go vet ./... && go test ./... && go build ./...)
else
  echo "go not found locally; using docker"
  docker run --rm -v "$PWD/server:/src" -w /src golang:1.24-alpine \
    sh -c "go vet ./... && go test ./... && go build ./..."
fi

echo "== compose config =="
docker compose config >/dev/null

echo "check: ok"
