#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"

DURATION=${1:-90s}
preflight
voters=$(pd_status "$(leader)" "' '.join(x[5:] for x in d['voters'])")
read -r -a vs <<<"$voters"
((${#vs[@]} >= 3)) || die "need 3 voters (have: $voters)"
X=${vs[0]}
Y=${vs[1]}
others=()
for h in $CHAOS_HOSPITALS; do [[ "$h" != "$X" && "$h" != "$Y" ]] && others+=("$h"); done

say "act: stop the PDs of node-$X and node-$Y for $DURATION (2 of 3 voters: no quorum)"
pumba_bg "$X" stop --restart --duration "$DURATION" "$(container "$X" pd)"
pumba_bg "$Y" stop --restart --duration "$DURATION" "$(container "$Y" pd)"
see "status page: node-$X and node-$Y on cluster.source = cache; messages keep flowing"

on_cache() { [[ "$(health "$X" "d['cluster']['source']")" == cache ]]; }
check "node-$X serves from its cached membership" 60 on_cache
id=$(ping "${others[0]}" "$X" || true)
if [[ -n "$id" ]]; then
  arrived() { delivered "$X" "$id"; }
  check "messaging continues without PD quorum (node-${others[0]} -> node-$X)" 60 arrived
fi
wait_pumba
back() { [[ -n "$(leader)" && "$(health "$X" "d['cluster']['source']")" == pd ]]; }
check "PD has a leader again and node-$X is back on PD" 120 back
summary
