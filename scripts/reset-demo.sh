#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

echo "Stopping stack and removing volumes..."
docker compose down -v

echo "Starting fresh stack..."
docker compose up -d --build

echo "Demo reset. Routes will be seeded automatically on first start."
echo "Site: https://localhost"
