#!/usr/bin/env bash
set -euo pipefail

NODE1="${NODE1:-http://127.0.0.1:8081}"
NODE2="${NODE2:-http://127.0.0.1:8082}"
OUT_DIR="${OUT_DIR:-./artifacts}"
STAMP="$(date +%Y%m%d_%H%M%S)"
OUT_FILE="${OUT_DIR}/metrics_${STAMP}.json"

mkdir -p "${OUT_DIR}"

cat > "${OUT_FILE}" <<EOF
{
  "captured_at": "$(date -u +"%Y-%m-%dT%H:%M:%SZ")",
  "node1": $(curl -s "${NODE1}/api/v1/metrics"),
  "node2": $(curl -s "${NODE2}/api/v1/metrics")
}
EOF

echo "Saved metrics to ${OUT_FILE}"
