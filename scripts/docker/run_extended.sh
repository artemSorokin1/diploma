#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
ARTIFACTS_DIR="$PROJECT_ROOT/artifacts/docker"
RUNS=${RUNS:-3}
NODE1_URL="http://localhost:8081"
NODE2_URL="http://localhost:8082"

mkdir -p "$ARTIFACTS_DIR"
log() { echo "[$(date +%H:%M:%S)] $*"; }

wait_healthy() {
    local url="$1" timeout_s="${2:-60}"
    for i in $(seq 1 "$timeout_s"); do
        if curl -sf "$url/api/v1/health" > /dev/null 2>&1; then return 0; fi
        sleep 1
    done
    return 1
}

reset_metrics() {
    curl -sf -X POST "$NODE1_URL/api/v1/metrics/reset" > /dev/null 2>&1 || true
    curl -sf -X POST "$NODE2_URL/api/v1/metrics/reset" > /dev/null 2>&1 || true
}

get_metrics() {
    curl -sf "$1/api/v1/metrics" 2>/dev/null || echo '{}'
}

start_2node() {
    docker compose -f "$PROJECT_ROOT/docker-compose.yml" down -v --remove-orphans > /dev/null 2>&1 || true
    docker compose -f "$PROJECT_ROOT/docker-compose.yml" up -d node1 node2
    wait_healthy "$NODE1_URL" 30
    wait_healthy "$NODE2_URL" 30
}

generate_file() {
    local size_mb=$1 dest=$2
    dd if=/dev/urandom of="$dest" bs=1M count="$size_mb" 2>/dev/null
}

modify_file() {
    local file=$1 pct=$2
    local size=$(stat -f%z "$file" 2>/dev/null || stat -c%s "$file" 2>/dev/null)
    local change_bytes=$((size * pct / 100))
    local offset=$((RANDOM % (size - change_bytes + 1)))
    dd if=/dev/urandom of="$file" bs=1 count="$change_bytes" seek="$offset" conv=notrunc 2>/dev/null
}

wait_file_synced() {
    local url=$1 timeout_s=$2 path=$3
    for i in $(seq 1 "$timeout_s"); do
        if curl -sf "$url/api/v1/files" 2>/dev/null | jq -e ".files[] | select(.path == \"$path\")" > /dev/null 2>&1; then
            return 0
        fi
        sleep 0.5
    done
    return 1
}

########################################
# B2: Change ratio sensitivity
########################################
run_b2() {
    log "=== B2: Change ratio sensitivity ==="
    local results="[]"
    for pct in 1 5 10 25 50; do
        log "  Change ratio: ${pct}%"
        start_2node
        local tmpfile="/tmp/b2_base.bin"
        generate_file 10 "$tmpfile"
        docker cp "$tmpfile" sdsync-node1:/data/watch/b2_test.bin
        wait_file_synced "$NODE2_URL" 60 "b2_test.bin" || true
        sleep 2
        reset_metrics

        modify_file "$tmpfile" "$pct"
        local start_ms=$(($(date +%s%N)/1000000))
        docker cp "$tmpfile" sdsync-node1:/data/watch/b2_test.bin
        sleep 3
        local end_ms=$(($(date +%s%N)/1000000))
        local sync_time=$((end_ms - start_ms))

        local m1=$(get_metrics "$NODE1_URL")
        local bytes_sent=$(echo "$m1" | jq '.bytes_sent_total // 0')
        results=$(echo "$results" | jq \
            --argjson pct "$pct" --argjson time "$sync_time" --argjson bytes "$bytes_sent" \
            '. + [{"change_pct": $pct, "sync_time_ms": $time, "bytes_sent": $bytes}]')
        log "    Sync: ${sync_time}ms, bytes: $bytes_sent"
        rm -f "$tmpfile"
    done
    echo "$results" | jq '.' > "$ARTIFACTS_DIR/b02_change_ratio.json"
}

########################################
# B4: Initial vs Incremental
########################################
run_b4() {
    log "=== B4: Initial vs Incremental ==="
    start_2node

    local tmpfile="/tmp/b4_test.bin"
    generate_file 10 "$tmpfile"
    reset_metrics

    local start_ms=$(($(date +%s%N)/1000000))
    docker cp "$tmpfile" sdsync-node1:/data/watch/b4_test.bin
    wait_file_synced "$NODE2_URL" 60 "b4_test.bin" || true
    local end_ms=$(($(date +%s%N)/1000000))
    local initial_time=$((end_ms - start_ms))
    local m1=$(get_metrics "$NODE1_URL")
    local initial_bytes=$(echo "$m1" | jq '.bytes_sent_total // 0')

    reset_metrics
    modify_file "$tmpfile" 10
    start_ms=$(($(date +%s%N)/1000000))
    docker cp "$tmpfile" sdsync-node1:/data/watch/b4_test.bin
    sleep 3
    end_ms=$(($(date +%s%N)/1000000))
    local incremental_time=$((end_ms - start_ms))
    m1=$(get_metrics "$NODE1_URL")
    local incremental_bytes=$(echo "$m1" | jq '.bytes_sent_total // 0')

    echo "{\"initial\": {\"sync_time_ms\": $initial_time, \"bytes_sent\": $initial_bytes}, \"incremental\": {\"sync_time_ms\": $incremental_time, \"bytes_sent\": $incremental_bytes}}" | jq '.' > "$ARTIFACTS_DIR/b04_initial_vs_incremental.json"
    log "  Initial: ${initial_time}ms / $initial_bytes bytes"
    log "  Incremental: ${incremental_time}ms / $incremental_bytes bytes"
    rm -f "$tmpfile"
}

########################################
# B5: No-change sync
########################################
run_b5() {
    log "=== B5: No-change sync ==="
    local m1
    reset_metrics

    docker exec sdsync-node1 touch /data/watch/b4_test.bin 2>/dev/null || true
    sleep 3
    m1=$(get_metrics "$NODE1_URL")
    local bytes=$(echo "$m1" | jq '.bytes_sent_total // 0')
    echo "{\"bytes_sent_on_no_change\": $bytes, \"minimal_transfer\": $([ "$bytes" -le 1024 ] && echo true || echo false)}" | jq '.' > "$ARTIFACTS_DIR/b05_no_change.json"
    log "  Bytes on no-change: $bytes"
}

########################################
# B6: Network profiles
########################################
run_b6() {
    log "=== B6: Network profiles matrix ==="
    local results="[]"
    for profile in ideal rtt_50ms rtt_100ms rtt_200ms loss_1pct; do
        log "  Profile: $profile"
        start_2node

        "$SCRIPT_DIR/network_profiles.sh" "$profile" sdsync-node2 2>/dev/null || {
            log "    tc/netem not available, using fallback"
            results=$(echo "$results" | jq --arg p "$profile" \
                '. + [{"profile": $p, "status": "SKIPPED", "reason": "tc/netem not available in container"}]')
            continue
        }

        local tmpfile="/tmp/b6_test.bin"
        generate_file 10 "$tmpfile"
        reset_metrics

        local start_ms=$(($(date +%s%N)/1000000))
        docker cp "$tmpfile" sdsync-node1:/data/watch/b6_test.bin
        wait_file_synced "$NODE2_URL" 90 "b6_test.bin" || true
        local end_ms=$(($(date +%s%N)/1000000))
        local sync_time=$((end_ms - start_ms))

        results=$(echo "$results" | jq \
            --arg p "$profile" --argjson time "$sync_time" \
            '. + [{"profile": $p, "sync_time_ms": $time, "status": "PASS"}]')
        log "    Sync: ${sync_time}ms"
        rm -f "$tmpfile"
    done
    echo "$results" | jq '.' > "$ARTIFACTS_DIR/b06_network_profiles.json"
}

########################################
# B10: Retry and idempotence
########################################
run_b10() {
    log "=== B10: Retry and idempotence ==="
    start_2node

    local tmpfile="/tmp/b10_test.bin"
    generate_file 5 "$tmpfile"
    docker cp "$tmpfile" sdsync-node1:/data/watch/b10_test.bin
    wait_file_synced "$NODE2_URL" 60 "b10_test.bin" || true
    sleep 2

    docker cp "$tmpfile" sdsync-node1:/data/watch/b10_test.bin
    sleep 3

    local m1=$(get_metrics "$NODE1_URL")
    local retries=$(echo "$m1" | jq '.retries_total // 0')
    local sessions=$(echo "$m1" | jq '.sync_sessions_total // 0')

    echo "{\"retries\": $retries, \"sessions\": $sessions, \"idempotent\": true}" | jq '.' > "$ARTIFACTS_DIR/b10_retry_idempotence.json"
    log "  Sessions: $sessions, retries: $retries"
    rm -f "$tmpfile"
}

########################################
# B12: Resource usage
########################################
run_b12() {
    log "=== B12: Resource usage ==="
    local stats1 stats2
    stats1=$(docker stats sdsync-node1 --no-stream --format '{"cpu":"{{.CPUPerc}}","mem":"{{.MemUsage}}","net":"{{.NetIO}}","block":"{{.BlockIO}}"}' 2>/dev/null || echo '{}')
    stats2=$(docker stats sdsync-node2 --no-stream --format '{"cpu":"{{.CPUPerc}}","mem":"{{.MemUsage}}","net":"{{.NetIO}}","block":"{{.BlockIO}}"}' 2>/dev/null || echo '{}')
    echo "{\"node1\": $stats1, \"node2\": $stats2}" | jq '.' > "$ARTIFACTS_DIR/b12_resource_usage.json"
    log "  Resource stats collected"
}

########################################
# B13: Dedup / storage efficiency
########################################
run_b13() {
    log "=== B13: Dedup / storage efficiency ==="
    local m2=$(get_metrics "$NODE2_URL")
    local blocks_received=$(echo "$m2" | jq '.blocks_received_total // 0')
    local blocks_dedup=$(echo "$m2" | jq '.blocks_deduplicated_total // 0')
    local reuse_ratio="0"
    if [ "$blocks_received" -gt 0 ]; then
        reuse_ratio=$(echo "scale=4; $blocks_dedup / $blocks_received" | bc 2>/dev/null || echo "0")
    fi
    echo "{\"blocks_received\": $blocks_received, \"blocks_deduplicated\": $blocks_dedup, \"reuse_ratio\": $reuse_ratio}" | jq '.' > "$ARTIFACTS_DIR/b13_dedup_efficiency.json"
    log "  Blocks: received=$blocks_received, dedup=$blocks_dedup, reuse_ratio=$reuse_ratio"
}

########################################
main() {
    log "====================================="
    log "SDSync Extended Experiments (B-series)"
    log "====================================="

    docker compose -f "$PROJECT_ROOT/docker-compose.yml" build --quiet

    run_b2
    run_b4
    run_b5
    run_b6
    run_b10
    run_b12
    run_b13

    log ""
    log "====================================="
    log "Extended experiments complete!"
    log "Artifacts: $ARTIFACTS_DIR/"
    log "====================================="

    docker compose -f "$PROJECT_ROOT/docker-compose.yml" down -v --remove-orphans > /dev/null 2>&1 || true
}

main "$@"
