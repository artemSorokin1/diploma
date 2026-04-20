#!/usr/bin/env bash
set -euo pipefail

# Demo: ручная порча блока в CAS для проверки Pdetect.
# Требуется передать HASH и CAS_DIR.

HASH="${HASH:-}"
CAS_DIR="${CAS_DIR:-./data/cas}"

if [[ -z "${HASH}" ]]; then
  echo "Usage: HASH=<block_hash> [CAS_DIR=./data/cas] bash scripts/demo_corruption.sh"
  exit 1
fi

BLOCK_PATH="${CAS_DIR}/${HASH:0:2}/${HASH}"
if [[ ! -f "${BLOCK_PATH}" ]]; then
  echo "Block not found: ${BLOCK_PATH}"
  exit 1
fi

echo "Corrupting block: ${BLOCK_PATH}"
printf 'CORRUPTED\n' > "${BLOCK_PATH}"
echo "Done. Trigger integrity check flow to verify detection."
