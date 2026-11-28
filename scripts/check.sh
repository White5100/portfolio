#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

BUN_BIN="$(command -v bun 2>/dev/null || true)"
if [ -z "$BUN_BIN" ] && [ -x "$HOME/.bun/bin/bun" ]; then
  BUN_BIN="$HOME/.bun/bin/bun"
fi
if [ -z "$BUN_BIN" ]; then
  echo "bun not found. Install bun or add it to PATH." >&2
  exit 1
fi

echo "== lint =="
"$BUN_BIN" run lint

echo "== demo routes =="
"$BUN_BIN" run validate:routes

echo "== client typecheck =="
"$BUN_BIN" run --cwd client check

echo "== client tests =="
"$BUN_BIN" run test

echo "== client build =="
"$BUN_BIN" run --cwd client build

echo "== go =="
if command -v go >/dev/null 2>&1; then
  (cd server && go vet ./... && go test ./... && go build ./...)
elif command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
  # MSYS_NO_PATHCONV keeps Git Bash from rewriting /src/server into a Windows path.
  MSYS_NO_PATHCONV=1 docker run --rm -v "$PWD:/src" -w /src/server golang:1.27.4-alpine3.24 \
    sh -c "go vet ./... && go test ./... && go build ./..."
else
  echo "go and docker daemon are unavailable; Go checks skipped"
fi

echo "== compose config =="
docker compose config >/dev/null

echo "check: ok"
