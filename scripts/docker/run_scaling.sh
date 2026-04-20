#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
ARTIFACTS_DIR="$PROJECT_ROOT/artifacts/docker"
FILE_MB=${FILE_MB:-10}

mkdir -p "$ARTIFACTS_DIR"
log() { echo "[$(date +%H:%M:%S)] $*" >&2; }

wait_healthy() {
    local url="$1" timeout_s="${2:-60}"
    for i in $(seq 1 "$timeout_s"); do
        if curl -sf "$url/api/v1/health" > /dev/null 2>&1; then return 0; fi
        sleep 1
    done
    return 1
}

reset_all_metrics() {
    for port in "$@"; do
        curl -sf -X POST "http://localhost:${port}/api/v1/metrics/reset" > /dev/null 2>&1 || true
    done
}

generate_file() {
    dd if=/dev/urandom of="$1" bs=1M count="$2" 2>/dev/null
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

run_scaling_test() {
    local num_nodes=$1
    local profile=$2
    local ports=()

    log "=== Scaling test: $num_nodes nodes ==="

    docker compose -f "$PROJECT_ROOT/docker-compose.yml" down -v --remove-orphans >/dev/null 2>&1 || true

    case $num_nodes in
        2) docker compose -f "$PROJECT_ROOT/docker-compose.yml" up -d node1 node2 >&2
           ports=(8081 8082) ;;
        3) docker compose -f "$PROJECT_ROOT/docker-compose.yml" --profile 3node up -d >&2
           ports=(8081 8082 8083) ;;
        5) docker compose -f "$PROJECT_ROOT/docker-compose.yml" --profile 5node up -d >&2
           ports=(8081 8082 8083 8084 8085) ;;
    esac

    for port in "${ports[@]}"; do
        wait_healthy "http://localhost:${port}" 60
        log "  Node :${port} healthy"
    done

    reset_all_metrics "${ports[@]}"

    local tmpfile="/tmp/scaling_test_${num_nodes}n.bin"
    generate_file "$tmpfile" "$FILE_MB"

    local start_ms=$(($(date +%s%N)/1000000))
    docker cp "$tmpfile" sdsync-node1:/data/watch/scale_test.bin >&2

    local all_synced=true
    for port in "${ports[@]:1}"; do
        if ! wait_file_synced "http://localhost:${port}" 120 "scale_test.bin"; then
            log "  Node :${port} did NOT sync in time"
            all_synced=false
        fi
    done
    local end_ms=$(($(date +%s%N)/1000000))
    local sync_time=$((end_ms - start_ms))

    local m1
    m1=$(curl -sf "http://localhost:8081/api/v1/metrics" 2>/dev/null || echo '{}')
    local bytes_sent=$(echo "$m1" | jq '.bytes_sent_total // 0')
    local sessions=$(echo "$m1" | jq '.sync_sessions_total // 0')

    local total_received=0
    for port in "${ports[@]:1}"; do
        local m
        m=$(curl -sf "http://localhost:${port}/api/v1/metrics" 2>/dev/null || echo '{}')
        local recv=$(echo "$m" | jq '.bytes_received_total // 0')
        total_received=$((total_received + recv))
    done

    log "  $num_nodes nodes: sync=${sync_time}ms, bytes_sent=${bytes_sent}, total_received=${total_received}, sessions=${sessions}, all_synced=${all_synced}"

    rm -f "$tmpfile"
    docker compose -f "$PROJECT_ROOT/docker-compose.yml" down -v --remove-orphans > /dev/null 2>&1 || true

    local synced_json="false"
    if [ "$all_synced" = "true" ]; then synced_json="true"; fi

    cat <<-JSONEOF
{
  "nodes": $num_nodes,
  "file_mb": $FILE_MB,
  "sync_time_ms": $sync_time,
  "bytes_sent": $bytes_sent,
  "total_received": $total_received,
  "sessions": $sessions,
  "all_synced": $synced_json
}
JSONEOF
}

main() {
    log "====================================="
    log "SDSync Scaling Experiments"
    log "====================================="

    local results="[]"
    for n in 2 3 5; do
        result=$(run_scaling_test "$n" "default")
        results=$(echo "$results" | jq --argjson r "$result" '. + [$r]')
    done

    echo "$results" | jq '.' > "$ARTIFACTS_DIR/scaling_results.json"
    log ""
    log "Scaling results saved to $ARTIFACTS_DIR/scaling_results.json"
    echo "$results" | jq '.'
}

main "$@"
