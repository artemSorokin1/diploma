#!/usr/bin/env bash
set -euo pipefail

# Demo: конфликтный announce + explicit resolve.

NODE1="${NODE1:-http://127.0.0.1:8081}"

REQ_FILE="${REQ_FILE:-/tmp/sdsync_conflict_announce.json}"
cat > "${REQ_FILE}" <<'EOF'
{
  "from_node_id": "node-2",
  "file_id": "f1",
  "path": "docs/a.txt",
  "version_id": "remote-v-demo",
  "parent_version_ids": ["not-local-parent"],
  "merkle_root": "remote-root",
  "size_bytes": 10,
  "chunk_count": 1,
  "created_at": "2026-01-01T00:00:00Z"
}
EOF

echo "[1/3] send conflict announce"
curl -s -X POST "${NODE1}/api/v1/sync/announce" \
  -H "Content-Type: application/json" \
  -d @"${REQ_FILE}" | jq .

echo "[2/3] check metrics (conflicts_total should grow)"
curl -s "${NODE1}/api/v1/metrics" | jq .

echo "[3/3] resolve conflict manually: set CONFLICT_ID env and rerun"
echo "Example:"
echo "  CONFLICT_ID=<id> bash scripts/demo_conflict.sh"

if [[ -n "${CONFLICT_ID:-}" ]]; then
  curl -s -X POST "${NODE1}/api/v1/conflicts/resolve" \
    -H "Content-Type: application/json" \
    -d "{\"conflict_id\":\"${CONFLICT_ID}\",\"strategy\":\"branch\"}" | jq .
fi
