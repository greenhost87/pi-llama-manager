#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd -- "${SCRIPT_DIR}/.." && pwd)"
BINARY_PATH="${ROOT_DIR}/pi-llama-manager"

usage() {
  cat <<'EOF'
Usage:
  ./scripts/run.sh <model-dir> <manifest> <server-bin> <pi-agent-dir>
EOF
}

if [[ ! -x "${BINARY_PATH}" ]]; then
  printf 'ERROR: missing executable %s\n' "${BINARY_PATH}" >&2
  exit 1
fi

if [[ $# -ne 4 ]]; then
  printf 'ERROR: expected 4 arguments, got %s\n\n' "$#" >&2
  usage >&2
  exit 1
fi

MODEL_DIR="$1"
MANIFEST="$2"
SERVER_BIN="$3"
PI_AGENT_DIR="$4"

cd "${ROOT_DIR}"

exec "${BINARY_PATH}" \
  --model-dir "${MODEL_DIR}" \
  --manifest "${MANIFEST}" \
  --server-bin "${SERVER_BIN}" \
  --pi-agent-dir "${PI_AGENT_DIR}"
