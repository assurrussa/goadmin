#!/usr/bin/env bash
# Build the starter with the GoAdmin checkout and its declared dependencies.
set -euo pipefail
repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
exec docker compose --project-directory "$repo/examples/starter" \
  -f "$repo/examples/starter/compose.yaml" -f "$repo/examples/starter/compose.local.yaml" "$@"
