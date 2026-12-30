#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

export AXIOM_HOST="${AXIOM_HOST:-127.0.0.1}"
export AXIOM_PORT="${AXIOM_PORT:-8787}"
export AXIOM_DATA_DIR="${AXIOM_DATA_DIR:-$ROOT_DIR/data}"

if [ -f "$ROOT_DIR/.env" ]; then
  set -a
  # shellcheck disable=SC1091
  source "$ROOT_DIR/.env"
  set +a
fi

if [ ! -x "$ROOT_DIR/bin/axiom" ]; then
  echo "AXIOM binary not found. Building production bundle (CARGO_BUILD_JOBS=2)..."
  make build
fi

echo "Starting AXIOM Engineering Intelligence Studio on http://${AXIOM_HOST}:${AXIOM_PORT}"
exec "$ROOT_DIR/bin/axiom"
