#!/usr/bin/env bash
# Pull the main branch, rebuild changed images and restart the stack.
#
# Installed as /usr/local/bin/routeproof-deploy and started by
# routeproof-deploy.timer. A manual run is safe: flock prevents overlap.
set -Eeuo pipefail

REPO_DIR="${REPO_DIR:-/srv/routeproof}"
BRANCH="${BRANCH:-main}"
PUBLIC_URL="${PUBLIC_URL:-https://cool-domain.online}"
ENV_FILE="${ENV_FILE:-$REPO_DIR/.env}"
HEALTH_TIMEOUT="${HEALTH_TIMEOUT:-180}"
COMPOSE_PARALLEL_LIMIT="${COMPOSE_PARALLEL_LIMIT:-1}"

log() { printf '%s routeproof-deploy: %s\n' "$(date -Is)" "$*"; }

resolve_compose() {
  if [ -n "${COMPOSE_FILE:-}" ]; then
    return
  fi
  if [ -f /etc/routeproof/docker-compose.prod.yml ]; then
    COMPOSE_FILE=/etc/routeproof/docker-compose.prod.yml
  elif [ -f "$REPO_DIR/deploy/docker-compose.prod.yml" ]; then
    COMPOSE_FILE="$REPO_DIR/deploy/docker-compose.prod.yml"
  else
    log "no production compose override found"
    exit 1
  fi
}

exec 9>/run/routeproof-deploy.lock
if ! flock -n 9; then
  log "another deploy is already running, skipping"
  exit 0
fi

if [ ! -d "$REPO_DIR/.git" ]; then
  log "repository not found in $REPO_DIR"
  exit 1
fi

cd "$REPO_DIR"
git config --global --add safe.directory "$REPO_DIR" >/dev/null 2>&1 || true

if [ ! -f "$ENV_FILE" ]; then
  log "missing $ENV_FILE"
  exit 1
fi

compose() {
  docker compose --env-file "$ENV_FILE" \
    -f "$REPO_DIR/docker-compose.yml" \
    -f "$COMPOSE_FILE" "$@"
}

git fetch --prune origin "$BRANCH"
LOCAL="$(git rev-parse HEAD)"
REMOTE="$(git rev-parse "origin/$BRANCH")"

if [ "$LOCAL" = "$REMOTE" ] && [ "${FORCE_DEPLOY:-0}" != "1" ]; then
  log "already at $LOCAL, ensuring the stack is up"
  resolve_compose
  compose up -d --remove-orphans
else
  log "deploying $REMOTE (current $LOCAL)"
  git reset --hard "origin/$BRANCH"
  resolve_compose
  export VERSION
  export COMMIT
  VERSION="$(git describe --tags --always 2>/dev/null || echo 0.1.0)"
  COMMIT="$(git rev-parse --short HEAD)"
  COMPOSE_PARALLEL_LIMIT="$COMPOSE_PARALLEL_LIMIT" compose build --pull
  compose up -d --remove-orphans
  docker image prune -f >/dev/null
  log "images rebuilt for $COMMIT"
fi

log "waiting for $PUBLIC_URL/api/health"
for _ in $(seq 1 "$HEALTH_TIMEOUT"); do
  body="$(curl -fsS --max-time 5 "$PUBLIC_URL/api/health" 2>/dev/null || true)"
  if printf '%s' "$body" | grep -q '"status":"ok"'; then
    log "health ok"
    exit 0
  fi
  sleep 1
done

log "health check failed after ${HEALTH_TIMEOUT}s"
compose ps || true
printf '%s\n' "${body:-<empty response>}"
exit 1
