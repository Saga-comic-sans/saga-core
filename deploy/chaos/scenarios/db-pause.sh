#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"

H=${1:-c}
DURATION=${2:-60s}
preflight
failed_before=$(sql "$H" "SELECT failed_count FROM pg_stat_archiver")
say "act: freeze node-$H's database for $DURATION"
pumba_bg "$H" pause --duration "$DURATION" "$(container "$H" postgres)"
see "node-$H's console errors for a minute; the other hospitals are unaffected"

degraded() { [[ "$(health "$H" "d['status']")" != ok ]]; }
check "node-$H reports its database unavailable" 30 degraded
wait_pumba
drained() { [[ "$(health "$H" "d['outbox']['unpublished']")" == 0 ]]; }
check "node-$H's outbox drains after the freeze" 120 drained
failed_after=$(sql "$H" "SELECT failed_count FROM pg_stat_archiver")
[[ "$failed_after" == "$failed_before" ]] && pass "WAL archiving never failed" || fail "archive failures: $failed_before -> $failed_after"
check "every hospital healthy" 120 all_healthy
summary
