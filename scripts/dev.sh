#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

echo "Starting postgres + 5 services + web..."
docker compose up -d --build

echo ""
echo "Site:  https://localhost"
echo "API:   http://127.0.0.1:8080/api/health"
echo "Logs:  docker compose logs -f"
echo ""
echo "For frontend hot reload run in another terminal:"
echo "  bun run dev:client"
