#!/bin/sh
# Load the two directions of the customer's route 2 into a running stack.
set -eu

BASE_URL="${BASE_URL:-http://127.0.0.1:8080}"
DIR="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)/demo/case-routes"

for direction in forward reverse; do
  file="$DIR/case-2-$direction.json"
  echo "POST $BASE_URL/api/routes <- case-2-$direction.json"
  curl -fsS -X POST "$BASE_URL/api/routes" \
    -H 'Content-Type: application/json' \
    --data-binary "@$file" >/dev/null
done

echo "loaded: case-2-forward, case-2-reverse"
