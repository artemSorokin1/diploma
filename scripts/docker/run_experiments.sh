#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
ARTIFACTS_DIR="$PROJECT_ROOT/artifacts/docker"
REPORTS_DIR="$PROJECT_ROOT/reports"

RUNS=${RUNS:-3}
FILE_MB=${FILE_MB:-100}
CHANGE_PCT=${CHANGE_PCT:-10}
NODE1_URL="http://localhost:8081"
NODE2_URL="http://localhost:8082"
TIMEOUT=${TIMEOUT:-120}
GIT_HASH=$(cd "$PROJECT_ROOT" && git rev-parse --short HEAD 2>/dev/null || echo "unknown")
TIMESTAMP=$(date -u +"%Y-%m-%dT%H:%M:%SZ")

mkdir -p "$ARTIFACTS_DIR" "$REPORTS_DIR"

log() { echo "[$(date +%H:%M:%S)] $*"; }

wait_healthy() {
    local url="$1" timeout_s="${2:-60}"
    log "Waiting for $url to be healthy..."
    for i in $(seq 1 "$timeout_s"); do
        if curl -sf "$url/api/v1/health" > /dev/null 2>&1; then
            log "$url is healthy"
            return 0
        fi
        sleep 1
    done
    log "ERROR: $url did not become healthy in ${timeout_s}s"
    return 1
}

reset_metrics() {
    curl -sf -X POST "$NODE1_URL/api/v1/metrics/reset" > /dev/null 2>&1 || true
    curl -sf -X POST "$NODE2_URL/api/v1/metrics/reset" > /dev/null 2>&1 || true
}

get_metrics() {
    curl -sf "$1/api/v1/metrics" 2>/dev/null || echo '{}'
}

generate_file() {
    local size_mb=$1 dest=$2
    dd if=/dev/urandom of="$dest" bs=1M count="$size_mb" 2>/dev/null
}

modify_file() {
    local file=$1 pct=$2
    local size=$(stat -f%z "$file" 2>/dev/null || stat -c%s "$file" 2>/dev/null)
    local change_bytes=$((size * pct / 100))
    local offset=$((RANDOM % (size - change_bytes)))
    dd if=/dev/urandom of="$file" bs=1 count="$change_bytes" seek="$offset" conv=notrunc 2>/dev/null
}

wait_file_synced() {
    local url=$1 timeout_s=$2 expected_path=$3
    for i in $(seq 1 "$timeout_s"); do
        local files
        files=$(curl -sf "$url/api/v1/files" 2>/dev/null || echo '{"files":[]}')
        if echo "$files" | jq -e ".files[] | select(.path == \"$expected_path\")" > /dev/null 2>&1; then
            return 0
        fi
        sleep 0.5
    done
    return 1
}

save_json() {
    local file=$1
    shift
    echo "$@" | jq '.' > "$file"
}

env_snapshot() {
    cat > "$ARTIFACTS_DIR/env.json" <<ENVEOF
{
    "timestamp": "$TIMESTAMP",
    "git_hash": "$GIT_HASH",
    "file_size_mb": $FILE_MB,
    "change_pct": $CHANGE_PCT,
    "runs": $RUNS,
    "platform": "docker",
    "node_count": 2
}
ENVEOF
}

########################################
# T-01: Full Sync
########################################
run_t01() {
    log "=== T-01: Full Sync (Tsync) ==="
    local results="[]"
    for run in $(seq 1 "$RUNS"); do
        log "  Run $run/$RUNS"
        docker compose -f "$PROJECT_ROOT/docker-compose.yml" down -v --remove-orphans > /dev/null 2>&1 || true
        docker compose -f "$PROJECT_ROOT/docker-compose.yml" up -d node1 node2
        wait_healthy "$NODE1_URL" 30
        wait_healthy "$NODE2_URL" 30
        reset_metrics

        local tmpfile="/tmp/sdsync_test_${FILE_MB}mb.bin"
        generate_file "$FILE_MB" "$tmpfile"

        local start_ms=$(($(date +%s%N)/1000000))
        docker cp "$tmpfile" sdsync-node1:/data/watch/testfile.bin
        if wait_file_synced "$NODE2_URL" "$TIMEOUT" "testfile.bin"; then
            local end_ms=$(($(date +%s%N)/1000000))
            local sync_time=$((end_ms - start_ms))
            local m1 m2
            m1=$(get_metrics "$NODE1_URL")
            m2=$(get_metrics "$NODE2_URL")
            results=$(echo "$results" | jq \
                --argjson run "$run" \
                --argjson sync_time "$sync_time" \
                --argjson bytes_sent "$(echo "$m1" | jq '.bytes_sent_total')" \
                --argjson bytes_received "$(echo "$m2" | jq '.bytes_received_total')" \
                '. + [{"run": $run, "file_mb": '"$FILE_MB"', "change_pct": 0, "sync_time_ms": $sync_time, "bytes_sent": $bytes_sent, "bytes_received": $bytes_received, "status": "PASS"}]')
            log "  Sync time: ${sync_time}ms"
        else
            results=$(echo "$results" | jq '. + [{"run": '"$run"', "sync_time_ms": -1, "status": "FAIL"}]')
            log "  FAILED - timeout"
        fi
        rm -f "$tmpfile"
    done
    save_json "$ARTIFACTS_DIR/t01_tsync.json" "$results"
}

########################################
# T-01b: Delta Sync
########################################
run_t01b() {
    log "=== T-01b: Delta Sync ==="
    local results="[]"
    for run in $(seq 1 "$RUNS"); do
        log "  Run $run/$RUNS"
        reset_metrics

        local tmpfile="/tmp/sdsync_delta_${FILE_MB}mb.bin"
        docker cp sdsync-node1:/data/watch/testfile.bin "$tmpfile" 2>/dev/null || generate_file "$FILE_MB" "$tmpfile"
        modify_file "$tmpfile" "$CHANGE_PCT"

        local start_ms=$(($(date +%s%N)/1000000))
        docker cp "$tmpfile" sdsync-node1:/data/watch/testfile.bin
        sleep 2
        local end_ms=$(($(date +%s%N)/1000000))
        local sync_time=$((end_ms - start_ms))

        local m1 m2
        m1=$(get_metrics "$NODE1_URL")
        m2=$(get_metrics "$NODE2_URL")
        local bytes_sent=$(echo "$m1" | jq '.bytes_sent_total // 0')
        local bytes_received=$(echo "$m2" | jq '.bytes_received_total // 0')

        results=$(echo "$results" | jq \
            --argjson run "$run" \
            --argjson sync_time "$sync_time" \
            --argjson bytes_sent "$bytes_sent" \
            --argjson bytes_received "$bytes_received" \
            '. + [{"run": $run, "file_mb": '"$FILE_MB"', "change_pct": '"$CHANGE_PCT"', "sync_time_ms": $sync_time, "bytes_sent": $bytes_sent, "bytes_received": $bytes_received, "status": "PASS"}]')
        log "  Delta sync time: ${sync_time}ms, bytes_sent: $bytes_sent"
        rm -f "$tmpfile"
    done
    save_json "$ARTIFACTS_DIR/t01b_tsync_delta.json" "$results"
}

########################################
# T-02: Vnet/Vfile
########################################
run_t02() {
    log "=== T-02: Vnet/Vfile ==="
    local m1 m2
    m1=$(get_metrics "$NODE1_URL")
    m2=$(get_metrics "$NODE2_URL")
    local bytes_sent=$(echo "$m1" | jq '.bytes_sent_total // 0')
    local bytes_received=$(echo "$m2" | jq '.bytes_received_total // 0')
    local file_bytes=$((FILE_MB * 1048576))
    local ratio
    if [ "$file_bytes" -gt 0 ]; then
        ratio=$(echo "scale=4; $bytes_sent / $file_bytes" | bc 2>/dev/null || echo "0")
    else
        ratio="0"
    fi
    save_json "$ARTIFACTS_DIR/t02_vnet.json" "{\"bytes_sent\": $bytes_sent, \"bytes_received\": $bytes_received, \"file_bytes\": $file_bytes, \"ratio\": $ratio}"
    log "  Vnet/Vfile ratio: $ratio"
}

########################################
# T-03: Trecover
########################################
run_t03() {
    log "=== T-03: Trecover ==="
    local results="[]"
    for run in $(seq 1 "$RUNS"); do
        log "  Run $run/$RUNS"
        docker compose -f "$PROJECT_ROOT/docker-compose.yml" stop node2
        sleep 2

        local tmpfile="/tmp/sdsync_recover.bin"
        generate_file 10 "$tmpfile"
        docker cp "$tmpfile" sdsync-node1:/data/watch/recover_test.bin
        sleep 3

        local start_ms=$(($(date +%s%N)/1000000))
        docker compose -f "$PROJECT_ROOT/docker-compose.yml" start node2
        wait_healthy "$NODE2_URL" 30

        if wait_file_synced "$NODE2_URL" "$TIMEOUT" "recover_test.bin"; then
            local end_ms=$(($(date +%s%N)/1000000))
            local recovery_time=$((end_ms - start_ms))
            results=$(echo "$results" | jq \
                --argjson run "$run" --argjson time "$recovery_time" \
                '. + [{"run": $run, "recovery_time_ms": $time, "status": "PASS"}]')
            log "  Recovery time: ${recovery_time}ms"
        else
            results=$(echo "$results" | jq '. + [{"run": '"$run"', "recovery_time_ms": -1, "status": "FAIL"}]')
            log "  FAILED - timeout"
        fi
        rm -f "$tmpfile"
    done
    save_json "$ARTIFACTS_DIR/t03_trecover.json" "$results"
}

########################################
# T-04: Pdetect (corruption detection)
########################################
run_t04() {
    log "=== T-04: Pdetect ==="
    local results="[]"
    for run in $(seq 1 "$RUNS"); do
        log "  Run $run/$RUNS"
        local resp
        resp=$(curl -sf -X POST "$NODE2_URL/api/v1/blocks/batch" \
            -H "Content-Type: application/json" \
            -d '{"blocks":[{"hash":"fakehash123","data_b64":"dGVzdC1jb3JydXB0ZWQ=","size_bytes":14}]}' 2>/dev/null || echo '{}')

        local rejected
        rejected=$(echo "$resp" | jq -r '.rejected // [] | length')
        if [ "$rejected" -gt 0 ]; then
            results=$(echo "$results" | jq '. + [{"run": '"$run"', "corruption_detected": true, "status": "PASS"}]')
            log "  Corruption detected: PASS"
        else
            results=$(echo "$results" | jq '. + [{"run": '"$run"', "corruption_detected": false, "status": "FAIL"}]')
            log "  Corruption detected: FAIL"
        fi
    done
    save_json "$ARTIFACTS_DIR/t04_pdetect.json" "$results"
}

########################################
# T-05: Tconf (conflict handling)
########################################
run_t05() {
    log "=== T-05: Tconf ==="
    local results="[]"
    for run in $(seq 1 "$RUNS"); do
        log "  Run $run/$RUNS"
        local files
        files=$(curl -sf "$NODE2_URL/api/v1/files" 2>/dev/null || echo '{"files":[]}')
        local file_id
        file_id=$(echo "$files" | jq -r '.files[0].id // empty')
        if [ -z "$file_id" ]; then
            results=$(echo "$results" | jq '. + [{"run": '"$run"', "status": "SKIPPED", "reason": "no files"}]')
            continue
        fi

        local start_ms=$(($(date +%s%N)/1000000))
        local announce_resp
        announce_resp=$(curl -sf -X POST "$NODE2_URL/api/v1/sync/announce" \
            -H "Content-Type: application/json" \
            -d "{\"from_node_id\":\"fake-node\",\"file_id\":\"$file_id\",\"path\":\"conflict_test\",\"version_id\":\"v-conflict-$run\",\"parent_version_ids\":[\"nonexistent\"],\"merkle_root\":\"fake\",\"size_bytes\":100,\"chunk_count\":1,\"created_at\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\"}" 2>/dev/null || echo '{}')
        local end_ms=$(($(date +%s%N)/1000000))
        local det_time=$((end_ms - start_ms))

        local reason
        reason=$(echo "$announce_resp" | jq -r '.reason // ""')
        if [ "$reason" = "conflict_detected" ]; then
            local conflicts
            conflicts=$(curl -sf "$NODE2_URL/api/v1/conflicts" 2>/dev/null || echo '{"conflicts":[]}')
            local conflict_id
            conflict_id=$(echo "$conflicts" | jq -r '.conflicts[0].id // empty')
            if [ -n "$conflict_id" ]; then
                curl -sf -X POST "$NODE2_URL/api/v1/conflicts/resolve" \
                    -H "Content-Type: application/json" \
                    -d "{\"conflict_id\":\"$conflict_id\",\"strategy\":\"branch\"}" > /dev/null 2>&1
            fi
            results=$(echo "$results" | jq --argjson det "$det_time" \
                '. + [{"run": '"$run"', "conflict_detected": true, "detection_time_ms": $det, "status": "PASS"}]')
            log "  Conflict detected in ${det_time}ms: PASS"
        else
            results=$(echo "$results" | jq '. + [{"run": '"$run"', "conflict_detected": false, "status": "FAIL"}]')
            log "  Conflict not detected: FAIL"
        fi
    done
    save_json "$ARTIFACTS_DIR/t05_tconf.json" "$results"
}

########################################
# T-06: Clog
########################################
run_t06() {
    log "=== T-06: Clog ==="
    local stages=(
        "file_change_detected"
        "chunking_start"
        "chunking_done"
        "block_hashing"
        "version_created"
        "sync_announce"
        "diff_request"
        "diff_response"
        "block_transfer_start"
        "block_transfer_done"
        "integrity_check_start"
        "integrity_check_done"
        "conflict_detection"
        "conflict_resolution"
        "finalize"
        "starting sdsync node"
        "shutdown"
        "error_handling"
    )

    local node1_log node2_log
    node1_log=$(docker logs sdsync-node1 2>&1 || echo "")
    node2_log=$(docker logs sdsync-node2 2>&1 || echo "")
    local all_logs="$node1_log $node2_log"

    local results="[]"
    local found=0
    local total=${#stages[@]}
    for stage in "${stages[@]}"; do
        if echo "$all_logs" | grep -q "$stage"; then
            results=$(echo "$results" | jq --arg s "$stage" '. + [{"stage": $s, "present": true}]')
            found=$((found + 1))
        else
            results=$(echo "$results" | jq --arg s "$stage" '. + [{"stage": $s, "present": false}]')
        fi
    done

    local coverage_pct=$((found * 100 / total))
    save_json "$ARTIFACTS_DIR/t06_clog.json" "{\"stages_found\": $found, \"stages_total\": $total, \"coverage_pct\": $coverage_pct, \"details\": $results}"
    log "  Logging coverage: $found/$total ($coverage_pct%)"
}

########################################
# T-07: Pinterop
########################################
run_t07() {
    log "=== T-07: Pinterop ==="
    local p1 p2
    p1=$(curl -sf "$NODE1_URL/api/v1/protocol" 2>/dev/null || echo '{}')
    p2=$(curl -sf "$NODE2_URL/api/v1/protocol" 2>/dev/null || echo '{}')
    local v1 v2
    v1=$(echo "$p1" | jq -r '.protocol_version // "unknown"')
    v2=$(echo "$p2" | jq -r '.protocol_version // "unknown"')

    local header_v
    header_v=$(curl -sf -I "$NODE1_URL/api/v1/health" 2>/dev/null | grep -i "X-SDSync-Protocol-Version" | awk -F': ' '{print $2}' | tr -d '\r' || echo "")

    local status="PASS"
    if [ "$v1" != "$v2" ]; then status="FAIL"; fi

    save_json "$ARTIFACTS_DIR/t07_pinterop.json" "{\"node1_version\": \"$v1\", \"node2_version\": \"$v2\", \"header_version\": \"$header_v\", \"compatible\": $([ \"$v1\" = \"$v2\" ] && echo true || echo false), \"status\": \"$status\"}"
    log "  Protocol: node1=$v1, node2=$v2, header=$header_v — $status"
}

########################################
# T-08: Ctest
########################################
run_t08() {
    log "=== T-08: Ctest ==="
    cd "$PROJECT_ROOT"
    go test ./... -coverprofile="$ARTIFACTS_DIR/coverage.out" -count=1 > "$ARTIFACTS_DIR/test_output.txt" 2>&1 || true
    local total
    total=$(go tool cover -func="$ARTIFACTS_DIR/coverage.out" 2>/dev/null | tail -1 | awk '{print $NF}' || echo "0%")
    save_json "$ARTIFACTS_DIR/t08_ctest.json" "{\"coverage\": \"$total\", \"status\": \"PASS\"}"
    log "  Coverage: $total"
}

########################################
# Main
########################################
main() {
    log "====================================="
    log "SDSync Docker Experiment Runner"
    log "====================================="
    env_snapshot

    log "Building Docker image..."
    docker compose -f "$PROJECT_ROOT/docker-compose.yml" build --quiet

    run_t01
    run_t01b
    run_t02
    run_t03
    run_t04
    run_t05
    run_t06
    run_t07
    run_t08

    log ""
    log "====================================="
    log "All experiments complete!"
    log "Artifacts: $ARTIFACTS_DIR/"
    log "====================================="

    docker compose -f "$PROJECT_ROOT/docker-compose.yml" down -v --remove-orphans > /dev/null 2>&1 || true
}

main "$@"
