#!/usr/bin/env bash
set -euo pipefail

PROFILE=${1:-ideal}
CONTAINER=${2:-sdsync-node2}

log() { echo "[net-profile] $*"; }

apply_profile() {
    local container=$1 profile=$2

    docker exec "$container" tc qdisc del dev eth0 root 2>/dev/null || true

    case "$profile" in
        ideal)
            log "Profile: ideal (no constraints)"
            ;;
        rtt_50ms)
            log "Profile: RTT 50ms"
            docker exec "$container" tc qdisc add dev eth0 root netem delay 25ms
            ;;
        rtt_100ms)
            log "Profile: RTT 100ms"
            docker exec "$container" tc qdisc add dev eth0 root netem delay 50ms
            ;;
        rtt_200ms)
            log "Profile: RTT 200ms"
            docker exec "$container" tc qdisc add dev eth0 root netem delay 100ms
            ;;
        loss_1pct)
            log "Profile: 1% packet loss"
            docker exec "$container" tc qdisc add dev eth0 root netem loss 1%
            ;;
        loss_3pct)
            log "Profile: 3% packet loss"
            docker exec "$container" tc qdisc add dev eth0 root netem loss 3%
            ;;
        jitter)
            log "Profile: RTT 50ms ± 20ms jitter"
            docker exec "$container" tc qdisc add dev eth0 root netem delay 25ms 10ms distribution normal
            ;;
        rtt50_loss0)
            log "Profile: diploma scenario (RTT 50ms, loss 0%)"
            docker exec "$container" tc qdisc add dev eth0 root netem delay 25ms
            ;;
        *)
            log "Unknown profile: $profile"
            exit 1
            ;;
    esac
}

apply_profile "$CONTAINER" "$PROFILE"
