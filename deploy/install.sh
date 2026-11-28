#!/usr/bin/env bash
# Bootstrap RouteProof on a fresh Ubuntu host. Run as root from this directory.
#
# Example:
#   sudo PUBLIC_BIND_IP=95.174.92.200 PUBLIC_SERVER_NAME=cool-domain.online \
#     ./install.sh
set -Eeuo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_URL="${REPO_URL:-https://github.com/niktar411/HAKATON-28-11-2026.git}"
BRANCH="${BRANCH:-main}"
REPO_DIR="${REPO_DIR:-/srv/routeproof}"
PUBLIC_SERVER_NAME="${PUBLIC_SERVER_NAME:-cool-domain.online}"
PUBLIC_BIND_IP="${PUBLIC_BIND_IP:-95.174.92.200}"
TLS_CERT_FILE="${TLS_CERT_FILE:-/etc/letsencrypt/live/${PUBLIC_SERVER_NAME}/fullchain.pem}"
TLS_KEY_FILE="${TLS_KEY_FILE:-/etc/letsencrypt/live/${PUBLIC_SERVER_NAME}/privkey.pem}"
SSH_KEY="${SSH_KEY:-}"
CONF_DIR="/etc/routeproof"
DEPLOY_NOW="${DEPLOY_NOW:-1}"

GIT_SSH_COMMAND=""
if [ -n "$SSH_KEY" ]; then
  GIT_SSH_COMMAND="ssh -i $SSH_KEY -o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new"
fi
export GIT_SSH_COMMAND

log() { printf '%s install: %s\n' "$(date -Is)" "$*"; }

if [ "$(id -u)" -ne 0 ]; then
  echo "run as root" >&2
  exit 1
fi

for cmd in git curl docker openssl; do
  command -v "$cmd" >/dev/null || { echo "missing $cmd" >&2; exit 1; }
done

if [ ! -f "$TLS_CERT_FILE" ] || [ ! -f "$TLS_KEY_FILE" ]; then
  echo "TLS files not found: $TLS_CERT_FILE / $TLS_KEY_FILE" >&2
  exit 1
fi

install -d -m 755 "$CONF_DIR"
install -m 644 "$SCRIPT_DIR/docker-compose.prod.yml" "$CONF_DIR/docker-compose.prod.yml"
install -m 644 "$SCRIPT_DIR/routeproof-deploy.service" /etc/systemd/system/routeproof-deploy.service
install -m 644 "$SCRIPT_DIR/routeproof-deploy.timer" /etc/systemd/system/routeproof-deploy.timer
install -m 755 "$SCRIPT_DIR/routeproof-deploy.sh" /usr/local/bin/routeproof-deploy

if [ ! -f "$CONF_DIR/routeproof.env" ]; then
  log "creating $CONF_DIR/routeproof.env"
  umask 077
  cat >"$CONF_DIR/routeproof.env" <<EOF
PUBLIC_BIND_IP=$PUBLIC_BIND_IP
PUBLIC_SERVER_NAME=$PUBLIC_SERVER_NAME
TLS_CERT_FILE=$TLS_CERT_FILE
TLS_KEY_FILE=$TLS_KEY_FILE
VERSION=0.1.0
COMMIT=dev
EOF
fi

if [ ! -d "$REPO_DIR/.git" ]; then
  log "cloning $REPO_URL into $REPO_DIR"
  git clone --branch "$BRANCH" "$REPO_URL" "$REPO_DIR"
fi
git config --global --add safe.directory "$REPO_DIR" >/dev/null 2>&1 || true
if [ -n "$GIT_SSH_COMMAND" ]; then
  git -C "$REPO_DIR" config core.sshCommand "$GIT_SSH_COMMAND"
  install -d -m 700 /root/.ssh
  ssh-keyscan -t ed25519 github.com 2>/dev/null >>/root/.ssh/known_hosts || true
  sort -u /root/.ssh/known_hosts -o /root/.ssh/known_hosts
fi

if [ ! -f "$REPO_DIR/.env" ]; then
  log "creating $REPO_DIR/.env"
  umask 077
  cat >"$REPO_DIR/.env" <<EOF
INTERNAL_TOKEN=$(openssl rand -hex 32)
PUBLIC_BIND_IP=$PUBLIC_BIND_IP
PUBLIC_SERVER_NAME=$PUBLIC_SERVER_NAME
TLS_CERT_FILE=$TLS_CERT_FILE
TLS_KEY_FILE=$TLS_KEY_FILE
VERSION=0.1.0
COMMIT=dev
EOF
fi

install -d -m 755 /etc/letsencrypt/renewal-hooks/deploy
cat >/etc/letsencrypt/renewal-hooks/deploy/routeproof-web.sh <<'EOF'
#!/bin/sh
# The web container mounts live/ symlinks; restart re-resolves them after renewal.
docker restart routeproof-web-1 >/dev/null 2>&1 || true
EOF
chmod 755 /etc/letsencrypt/renewal-hooks/deploy/routeproof-web.sh

systemctl daemon-reload
systemctl enable routeproof-deploy.timer

log "installed; forcing the first deploy"
systemctl set-environment FORCE_DEPLOY=1
deploy_rc=0
systemctl start routeproof-deploy.service || deploy_rc=$?
systemctl unset-environment FORCE_DEPLOY
if [ "$deploy_rc" -ne 0 ]; then
  log "first deploy failed with code $deploy_rc"
  exit "$deploy_rc"
fi

if [ "$DEPLOY_NOW" = "1" ]; then
  systemctl status routeproof-deploy.service --no-pager --lines=20 || true
fi

systemctl enable --now routeproof-deploy.timer
log "done; timer status:"
systemctl list-timers routeproof-deploy.timer --no-pager || true
