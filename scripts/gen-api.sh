#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

# Optional: generate TypeScript types from the public OpenAPI contract.
# The scaffold uses hand-written types in client/src/lib/types.ts; run this when
# the contract stabilizes.
bun x openapi-typescript api/openapi.yaml -o client/src/lib/api-schema.d.ts
