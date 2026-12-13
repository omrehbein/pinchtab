#!/usr/bin/env bash
# Validate the embedded Monitor distribution, or import a local Monitor dist.
set -euo pipefail

cd "$(dirname "$0")/.."
exec go run ./scripts/build-all-platforms --dashboard-only "$@"
