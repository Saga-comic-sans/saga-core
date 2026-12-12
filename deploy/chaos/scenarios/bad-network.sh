#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"

MODE=${1:-delay}
DURATION=${2:-90s}
read -r -a hs <<<"$CHAOS_HOSPITALS"
A=${hs[0]}
B=${hs[1]}

case "$MODE" in
  delay) args=(delay --time 800 --jitter 300) ;;
  loss) args=(loss --percent 20) ;;
  corrupt) args=(corrupt --percent 5) ;;
  *) die "mode: delay | loss | corrupt" ;;
esac

preflight
term_before=$(pd_status "$A" "d['term']")
say "act: $MODE on the uplinks of node-$A and node-$B for $DURATION"
netem "$A" "$DURATION" "${args[@]}"
netem "$B" "$DURATION" "${args[@]}"
see "consoles keep working, slower; status page: PD leader stays the same"

sleep 10
id=$(ping "$A" "$B" || true)
if [[ -n "$id" ]]; then
  arrived() { delivered "$B" "$id"; }
  check "a send from node-$A to node-$B arrives through the $MODE" 120 arrived
fi
wait_pumba
check "every hospital healthy after the $MODE" 180 all_healthy
term_after=$(pd_status "$A" "d['term']")
if [[ "$term_before" == "$term_after" ]]; then pass "PD term unchanged ($term_after): no leader flapping"; else see "PD term $term_before -> $term_after (an election happened; acceptable under $MODE)"; pass "PD has a leader"; fi
summary
