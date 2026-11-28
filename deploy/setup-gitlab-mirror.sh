#!/usr/bin/env bash
# Create a public GitLab.com project and configure /srv/routeproof to mirror
# main there after every successful deploy. Run as root on the server.
#
#   sudo GITLAB_TOKEN=<personal access token with api scope> ./setup-gitlab-mirror.sh
set -Eeuo pipefail

: "${GITLAB_TOKEN:?set GITLAB_TOKEN}"
GITLAB_HOST="${GITLAB_HOST:-gitlab.com}"
PROJECT_NAME="${PROJECT_NAME:-RouteProof}"
PROJECT_PATH="${PROJECT_PATH:-routeproof}"
VISIBILITY="${VISIBILITY:-public}"
REPO_DIR="${REPO_DIR:-/srv/routeproof}"

api() {
  curl -fsS --header "PRIVATE-TOKEN: $GITLAB_TOKEN" "$@"
}

user_json="$(api "https://$GITLAB_HOST/api/v4/user")"
username="$(printf '%s' "$user_json" | grep -o '"username":"[^"]*"' | head -n1 | cut -d'"' -f4)"
if [ -z "$username" ]; then
  echo "cannot read the GitLab username; check the token" >&2
  exit 1
fi

encoded="$(printf '%s' "$username/$PROJECT_PATH" | sed 's#/#%2F#g')"
project_json="$(api "https://$GITLAB_HOST/api/v4/projects/$encoded" 2>/dev/null || true)"
if [ -z "$project_json" ]; then
  project_json="$(api --request POST \
    --data "name=$PROJECT_NAME" \
    --data "path=$PROJECT_PATH" \
    --data "visibility=$VISIBILITY" \
    --data "description=RouteProof: симулятор телематики и интеллектуальный контроль маршрутов" \
    "https://$GITLAB_HOST/api/v4/projects")"
fi

web_url="$(printf '%s' "$project_json" | grep -o '"web_url":"[^"]*"' | head -n1 | cut -d'"' -f4)"
if [ -z "$web_url" ]; then
  echo "cannot create or read the GitLab project" >&2
  exit 1
fi

remote="https://$GITLAB_HOST/$username/$PROJECT_PATH.git"

install -d -m 755 /etc/routeproof
umask 077
cat >/etc/routeproof/gitlab.env <<EOF
GITLAB_REMOTE=$remote
GITLAB_TOKEN=$GITLAB_TOKEN
EOF

cat >/etc/routeproof/gitlab-askpass.sh <<'EOF'
#!/bin/sh
case "$1" in
  Username*) printf '%s\n' oauth2 ;;
  Password*) printf '%s\n' "${GITLAB_TOKEN:-}" ;;
esac
EOF
chmod 700 /etc/routeproof/gitlab-askpass.sh

GIT_TERMINAL_PROMPT=0 GIT_ASKPASS=/etc/routeproof/gitlab-askpass.sh \
  GITLAB_TOKEN="$GITLAB_TOKEN" \
  git -C "$REPO_DIR" push --force "$remote" "refs/heads/main:refs/heads/main" --tags

echo "mirror=$web_url"
