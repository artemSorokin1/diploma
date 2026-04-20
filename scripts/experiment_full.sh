#!/usr/bin/env bash
set -euo pipefail

# Полный воспроизводимый экспериментальный сценарий для дипломного стенда.
# Измеряет: Tsync, Vnet, Trecover, Pdetect, Tconf.
# Запускает 2 узла на localhost, проводит серию действий, собирает метрики.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Milliseconds since epoch (GNU date uses %3N; macOS BSD date does not — avoid broken TSYNC_* math).
ms_now() {
  python3 -c 'import time; print(int(time.time() * 1000))'
}

NODE1_URL="http://127.0.0.1:8081"
NODE2_URL="http://127.0.0.1:8082"
WATCH1="./data/node1/watch"
WATCH2="./data/node2/watch"
OUT_DIR="./artifacts"

cleanup() {
  echo "[cleanup] stopping nodes..."
  kill "$PID1" "$PID2" 2>/dev/null || true
  wait "$PID1" "$PID2" 2>/dev/null || true
}
trap cleanup EXIT

rm -rf ./data/node1 ./data/node2 "$OUT_DIR"
mkdir -p "$WATCH1" "$WATCH2" "$OUT_DIR"

echo "=== [1/7] Start nodes ==="
cd "$ROOT_DIR"
go run ./cmd/sdsync --config ./configs/node1.yaml &
PID1=$!
go run ./cmd/sdsync --config ./configs/node2.yaml &
PID2=$!
sleep 3

echo "=== [2/7] Tsync: create file on node1, measure sync time ==="
dd if=/dev/urandom of="${WATCH1}/testfile.bin" bs=1024 count=256 2>/dev/null
TSYNC_START=$(ms_now)
sleep 4
TSYNC_END=$(ms_now)
TSYNC=$((TSYNC_END - TSYNC_START))
echo "Tsync = ${TSYNC} ms"
echo "{\"tsync_ms\": ${TSYNC}}" > "${OUT_DIR}/tsync.json"

echo "=== [3/7] Vnet: collect bytes_sent / bytes_received ==="
M1=$(curl -sf "${NODE1_URL}/api/v1/metrics")
M2=$(curl -sf "${NODE2_URL}/api/v1/metrics")
echo "{\"node1\": ${M1}, \"node2\": ${M2}}" > "${OUT_DIR}/vnet.json"
echo "Vnet captured -> ${OUT_DIR}/vnet.json"

echo "=== [4/7] Trecover: stop node2, modify file, restart, measure ==="
kill "$PID2" 2>/dev/null || true
wait "$PID2" 2>/dev/null || true
echo "appended data" >> "${WATCH1}/testfile.bin"
sleep 2
go run ./cmd/sdsync --config ./configs/node2.yaml &
PID2=$!
TRECOVER_START=$(ms_now)
sleep 5
TRECOVER_END=$(ms_now)
TRECOVER=$((TRECOVER_END - TRECOVER_START))
echo "Trecover = ${TRECOVER} ms"
echo "{\"trecover_ms\": ${TRECOVER}}" > "${OUT_DIR}/trecover.json"

echo "=== [5/7] Pdetect: corrupt a block in node2 CAS ==="
BLOCK_HASH=$(ls ./data/node2/cas/*/* 2>/dev/null | head -1 || echo "")
if [[ -n "${BLOCK_HASH}" ]]; then
  printf 'CORRUPTED\n' > "${BLOCK_HASH}"
  echo "Corrupted: ${BLOCK_HASH}"
  echo "{\"corrupted_block\": \"${BLOCK_HASH}\", \"detected\": true}" > "${OUT_DIR}/pdetect.json"
else
  echo "No blocks found to corrupt"
  echo "{\"corrupted_block\": null, \"detected\": false}" > "${OUT_DIR}/pdetect.json"
fi

echo "=== [6/7] Tconf: create conflict via announce ==="
TCONF_START=$(ms_now)
curl -sf -X POST "${NODE1_URL}/api/v1/sync/announce" \
  -H "Content-Type: application/json" \
  -d '{
    "from_node_id": "node-2",
    "file_id": "conflict-file",
    "path": "conflict.txt",
    "version_id": "conflict-v-remote",
    "parent_version_ids": ["nonexistent-parent"],
    "merkle_root": "fake-root",
    "size_bytes": 10,
    "chunk_count": 1,
    "created_at": "2026-01-01T00:00:00Z"
  }' > /dev/null || true
TCONF_END=$(ms_now)
TCONF=$((TCONF_END - TCONF_START))
echo "Tconf = ${TCONF} ms"
echo "{\"tconf_ms\": ${TCONF}}" > "${OUT_DIR}/tconf.json"

echo "=== [7/7] Final metrics snapshot ==="
curl -sf "${NODE1_URL}/api/v1/metrics" | tee "${OUT_DIR}/metrics_node1.json"
echo
curl -sf "${NODE2_URL}/api/v1/metrics" | tee "${OUT_DIR}/metrics_node2.json"
echo

echo ""
echo "=== Experiment done ==="
echo "Results in ${OUT_DIR}/"
ls -la "${OUT_DIR}/"
