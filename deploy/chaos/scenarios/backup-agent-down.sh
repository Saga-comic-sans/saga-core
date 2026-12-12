#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"

OWNER=${1:-a}
DURATION=${2:-60s}
preflight
R=$(backup_health "$OWNER" "d['placement']['replicas'][0][5:]")
[[ "$R" != "?" ]] || die "node-$OWNER has no backup placement yet"
failed_before=$(sql "$OWNER" "SELECT failed_count FROM pg_stat_archiver")

say "act: stop node-$R's backup agent (a replica of node-$OWNER) for $DURATION"
pumba_bg "$R" stop --restart --duration "$DURATION" "$(container "$R" backup)"
sleep 5
for i in 1 2 3; do
  sql "$OWNER" "SELECT pg_switch_wal()" >/dev/null
  sleep 2
done
see "node-$OWNER's backup page: lag rises for node-$R only; archiving continues locally"

lagging() { local l; l=$(backup_health "$OWNER" "d['backup']['replicas']['node-$R']['lag']"); [[ "$l" != "?" && "$l" -ge 1 ]]; }
check "node-$OWNER queues for the missing replica" 60 lagging
wait_pumba
caught_up() { [[ "$(backup_health "$OWNER" "d['backup']['replicas']['node-$R']['lag']")" == 0 ]]; }
check "node-$R catches up in order after it returns" 180 caught_up
failed_after=$(sql "$OWNER" "SELECT failed_count FROM pg_stat_archiver")
[[ "$failed_after" == "$failed_before" ]] && pass "Postgres archiving never blocked" || fail "archive failures: $failed_before -> $failed_after"
f=$(on_host "$R" docker exec "$(container "$R" backup)" sh -c "ls /var/lib/saga/backups/peers/node-$OWNER/wal/*.age | tail -1")
hdr=$(on_host "$R" docker exec "$(container "$R" backup)" head -c 21 "$f")
[[ "$hdr" == "age-encryption.org/v1" ]] && pass "node-$R stores node-$OWNER's WAL encrypted ($hdr)" || fail "replica file is not age-encrypted"
summary
