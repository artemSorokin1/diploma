#!/usr/bin/env bash
set -euo pipefail

# Demo: базовая синхронизация между двумя узлами.
# Ожидание: после изменения файла на node1 версия анонсируется на node2.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
NODE1="${NODE1:-http://127.0.0.1:8081}"
NODE2="${NODE2:-http://127.0.0.1:8082}"

echo "[1/3] health checks"
curl -sf "${NODE1}/api/v1/health" >/dev/null
curl -sf "${NODE2}/api/v1/health" >/dev/null

echo "[2/3] inspect peers and files"
curl -s "${NODE1}/api/v1/peers" | jq .
curl -s "${NODE1}/api/v1/files" | jq .

echo "[3/3] metrics snapshot"
curl -s "${NODE1}/api/v1/metrics" | jq .
curl -s "${NODE2}/api/v1/metrics" | jq .

echo "Done. Edit file in watch_dir of node1 and rerun metrics."
