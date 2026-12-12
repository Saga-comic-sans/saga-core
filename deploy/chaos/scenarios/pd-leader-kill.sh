#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"

preflight
L=$(leader)
applied_before=$(pd_status "$L" "d['applied_index']")
DOWN=${1:-20s}
say "act: the PD leader (node-$L) crashes (SIGKILL) and comes back after $DOWN"
pumba_bg "$L" stop --time 0 --restart --duration "$DOWN" "$(container "$L" pd)"
see "status page: a new leader within seconds; consoles unaffected"

new_leader() { local n; n=$(leader); [[ -n "$n" && "$n" != "$L" ]]; }
check "another PD becomes leader" 30 new_leader
caught_up() { local a; a=$(pd_status "$L" "d['applied_index']"); [[ "$a" != "?" && "$a" -ge "$applied_before" ]]; }
wait_pumba
check "the killed PD restarts and catches up" 90 caught_up
check "every hospital healthy" 120 all_healthy
summary
