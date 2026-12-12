#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"

H=${1:-b}
DURATION=${2:-2m}
others=()
for x in $CHAOS_HOSPITALS; do [[ "$x" != "$H" ]] && others+=("$x"); done
FROM=${others[0]}

preflight
say "act: hospital $H loses its internet uplink for $DURATION"
dl_before=$(dead_letters "$H")
netem "$H" "$DURATION" loss --percent 100
see "consoles of ${others[*]}: node-$H offline; status page: messages to node-$H pending"
see "node-$H's local door: $(url "$H" web) still works for staff inside the hospital"

cut_seen() { [[ "$(peer_nats "$FROM" "$H")" != ok ]]; }
check "node-$FROM sees node-$H unreachable" 60 cut_seen
local_ok() { [[ "$(health "$H" "d['db']")" == ok && "$(health "$H" "d['nats']['local']")" == ok ]]; }
check "node-$H keeps working locally (database and its own NATS up)" 30 local_ok

id=$(ping "$FROM" "$H" || true)
if [[ -n "$id" ]]; then
  pass "node-$FROM still accepts a send to node-$H while it is cut off ($id)"
  sleep 5
  if delivered "$H" "$id"; then fail "the send crossed a cut link"; else pass "the send waits in node-$FROM's stream"; fi
else
  see "pings need DEV_ENDPOINTS=true; skipping the send check"
fi

say "waiting for the uplink to come back"
wait_pumba
check "every hospital healthy again" 180 all_healthy
if [[ -n "${id:-}" ]]; then
  delivered_now() { delivered "$H" "$id"; }
  check "the queued send arrives exactly once" 120 delivered_now
fi
[[ "$(dead_letters "$H")" == "$dl_before" ]] && pass "no dead letters on node-$H" || fail "new dead letters on node-$H"
summary
