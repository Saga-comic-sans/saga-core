#!/usr/bin/env bash
set -euo pipefail

DIR=$(cd "$(dirname "$0")" && pwd)

usage() {
  cat <<'EOF'
saga chaos scenarios (Pumba)

  chaos.sh list                          scenarios and their arguments
  chaos.sh <scenario> [args]             run one scenario
  chaos.sh all                           run the safe set in demo order

Target: CHAOS_TARGET=compose (dev stack, default) or incus (VPS, one Incus
container per hospital); see chaos.env.example.
EOF
}

list() {
  cat <<'EOF'
uplink-cut        [hospital=b] [duration=2m]      hospital loses its internet link; offline-first, queued sends delivered once
bad-network       [delay|loss|corrupt] [90s]      degraded WAN on two hospitals; still works, leader stable
pd-leader-kill    [down=20s]                      PD leader crashes; new leader, crashed PD returns and catches up
pd-quorum-loss    [duration=90s]                  stop 2 of 3 PD voters; nodes run on cache, messaging continues
db-pause          [hospital=c] [duration=60s]     freeze a database; outbox and archiving recover
backup-agent-down [owner=a] [duration=60s]        stop a backup replica; owner queues, replica catches up, files encrypted
add-node          [hospital=d] [name city lat lng] (VPS) a new hospital joins: created, signed on the laptop, admitted, linked, backed up
EOF
  echo
  echo "Destructive acts (not in 'all'): deploy/recovery/drill-restore.sh, drill-decommission.sh, drill-pd-quorum.sh"
}

case "${1:-}" in
  ""|-h|--help) usage ;;
  list) list ;;
  all)
    while read -r name args; do
      read -r -a argv <<<"$args"
      bash "$DIR/scenarios/$name.sh" ${argv[@]+"${argv[@]}"} || exit 1
    done <<'EOF'
uplink-cut
bad-network delay
pd-leader-kill
backup-agent-down
db-pause
pd-quorum-loss
EOF
    ;;
  *)
    s=$1
    shift
    [[ -f "$DIR/scenarios/$s.sh" ]] || { echo "unknown scenario: $s" >&2; list; exit 1; }
    bash "$DIR/scenarios/$s.sh" "$@"
    ;;
esac
