#!/usr/bin/env bash
source "$(dirname "$0")/../lib.sh"

H=${1:-d}
NAME=${2:-CHU Tlemcen}
CITY=${3:-Tlemcen}
LAT=${4:-34.8828}
LNG=${5:--1.3167}
VPS_SH=$(cd "$CHAOS_DIR/../vps" && pwd)/vps.sh

[[ "$CHAOS_TARGET" == incus ]] || die "add-node runs on the VPS (CHAOS_TARGET=incus)"
[[ " $CHAOS_HOSPITALS " != *" $H "* ]] || die "node-$H is already in CHAOS_HOSPITALS; to rehearse again, remove it first (deploy/vps/README.md)"

preflight
L=$(leader)
voters_before=$(pd_status "$L" "len(d['voters'])")

say "act: $NAME (node-$H) joins the network"
if incus info "hosp-$H" >/dev/null 2>&1; then
  see "hosp-$H already exists; reusing it"
else
  say "creating hosp-$H: its own container, bridge, Docker and local door"
  "$VPS_SH" add-hospital "$H" || die "could not create hosp-$H"
fi
say "copying the images the network runs into hosp-$H"
"$VPS_SH" ship "$H" >/dev/null || die "could not copy the images into hosp-$H"
pass "hosp-$H is ready to be admitted"

echo
see "now on the admin laptop (the root key never leaves it):"
see "  VPS_IP=$CHAOS_RELAY_IP deploy/vps/admit.sh $H \"$NAME\" $CITY $LAT $LNG"
see "compare the fingerprint it shows with the one hosp-$H printed, sign, and it installs and starts hosp-$H"
echo

CHAOS_HOSPITALS="$CHAOS_HOSPITALS $H"
healthy() { [[ "$(health "$H" "d['status']")" == ok ]]; }
check "node-$H is up and healthy (waits for the admission, up to 20 min)" 1200 healthy

learner() { [[ "$(pd_status "$(leader)" "'node-$H' in d['learners']")" == True ]]; }
check "PD admitted node-$H as a learner" 120 learner

voters_after=$(pd_status "$(leader)" "len(d['voters'])")
[[ "$voters_after" == "$voters_before" ]] && pass "voters stay at $voters_after (an odd count keeps PD's majority rule safe)" || fail "voters changed: $voters_before -> $voters_after"

check "every hospital reaches node-$H and node-$H reaches every hospital" 240 all_healthy

on_pd() { [[ "$(health "$H" "d['cluster']['source']")" == pd ]]; }
check "node-$H reads its membership from PD" 60 on_pd

placed() { [[ "$(backup_health "$H" "len(d['placement']['replicas'])")" == 2 ]]; }
check "node-$H's encrypted backups are placed on 2 peers" 240 placed

summary
