#!/usr/bin/env bash
set -euo pipefail

CHAOS_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
[[ -f "$CHAOS_DIR/chaos.env" ]] && source "$CHAOS_DIR/chaos.env"

CHAOS_TARGET=${CHAOS_TARGET:-compose}
CHAOS_HOSPITALS=${CHAOS_HOSPITALS:-a b c}
CHAOS_HOST=${CHAOS_HOST:-localhost}
PUMBA_IMAGE=${PUMBA_IMAGE:-gaiaadm/pumba:0.11.4}
TC_IMAGE=${TC_IMAGE:-ghcr.io/alexei-led/pumba-alpine-nettools@sha256:02a82ce2d64796dbf08fd1277c223eae5b9c9610337ddcb8417da01038cb43a6}
CHAOS_RELAY_IP=${CHAOS_RELAY_IP:-$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for (i = 1; i < NF; i++) if ($i == "src") print $(i + 1)}')}
DEMO_EMAIL=${DEMO_EMAIL:-yacine.haddad@chu-alger.dz}
DEMO_PASSWORD=${DEMO_PASSWORD:-saga-demo-2026}

PASSES=0
FAILS=0

say()  { printf '\033[1m[chaos]\033[0m %s\n' "$*"; }
see()  { printf '\033[36m  look:\033[0m %s\n' "$*"; }
pass() { printf '\033[32m  PASS\033[0m %s\n' "$*"; PASSES=$((PASSES + 1)); }
fail() { printf '\033[31m  FAIL\033[0m %s\n' "$*"; FAILS=$((FAILS + 1)); }
die()  { printf '\033[31m[chaos]\033[0m %s\n' "$*" >&2; exit 1; }

summary() {
  echo
  if ((FAILS == 0)); then say "scenario passed ($PASSES checks)"; else say "scenario FAILED ($FAILS of $((PASSES + FAILS)) checks)"; exit 1; fi
}

index_of() {
  local i=1 h
  for h in $CHAOS_HOSPITALS; do
    [[ "$h" == "$1" ]] && { echo "$i"; return; }
    i=$((i + 1))
  done
  die "unknown hospital '$1' (CHAOS_HOSPITALS=$CHAOS_HOSPITALS)"
}

container() {
  local h=$1 svc=$2
  if [[ "$CHAOS_TARGET" == incus ]]; then
    echo "$svc"
  else
    echo "saga-$svc-$h"
  fi
}

uplink() {
  local h=$1
  if [[ "$CHAOS_TARGET" == incus ]]; then
    echo "uplink pd node backup"
  else
    echo "$(container "$h" pd) $(container "$h" nats) $(container "$h" backup) $(container "$h" node)"
  fi
}

on_host() {
  local h=$1
  shift
  if [[ "$CHAOS_TARGET" == incus ]]; then
    incus exec "hosp-$h" -- "$@"
  else
    "$@"
  fi
}

pumba() {
  local h=$1
  shift
  on_host "$h" docker run --rm -v /var/run/docker.sock:/var/run/docker.sock "$PUMBA_IMAGE" "$@"
}

PUMBA_PIDS=()

pumba_bg() {
  local h=$1
  shift
  pumba "$h" "$@" >>"/tmp/chaos-pumba-$h.log" 2>&1 &
  PUMBA_PIDS+=($!)
}

wait_pumba() {
  local p
  for p in ${PUMBA_PIDS[@]+"${PUMBA_PIDS[@]}"}; do
    wait "$p" 2>/dev/null || true
  done
  PUMBA_PIDS=()
}

interfaces() {
  local h=$1 c=$2 n
  n=$(on_host "$h" docker inspect -f '{{len .NetworkSettings.Networks}}' "$c")
  local i
  for ((i = 0; i < n; i++)); do echo "eth$i"; done
}

wan_targets() {
  local h=$1 c=$2 net
  if [[ "$CHAOS_TARGET" == incus ]]; then
    [[ -n "$CHAOS_RELAY_IP" ]] || die "set CHAOS_RELAY_IP (the VPS public IP)"
    echo "--target $CHAOS_RELAY_IP/32"
    return
  fi
  for net in $(docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$c"); do
    [[ "$net" == saga-wan-* ]] || continue
    echo "--target $(docker network inspect -f '{{range .IPAM.Config}}{{.Subnet}}{{end}}' "$net")"
  done
}

netem() {
  local h=$1 duration=$2
  shift 2
  local c iface targets
  for c in $(uplink "$h"); do
    targets=$(wan_targets "$h" "$c" | tr '\n' ' ')
    for iface in $(interfaces "$h" "$c"); do
      pumba_bg "$h" netem --duration "$duration" --interface "$iface" $targets --tc-image "$TC_IMAGE" "$@" "$c"
    done
  done
}

port_base() {
  case "$1" in
    node) echo 808 ;;
    pd) echo 708 ;;
    backup) echo 918 ;;
    web) echo 300 ;;
  esac
}

inner_port() {
  case "$1" in
    node) echo 8080 ;;
    pd) echo 7080 ;;
    backup) echo 9080 ;;
    web) echo 3000 ;;
  esac
}

url() {
  local h=$1 svc=$2
  if [[ "$CHAOS_TARGET" == incus ]]; then
    echo "http://127.0.0.1:$(inner_port "$svc")"
  else
    echo "http://$CHAOS_HOST:$(port_base "$svc")$(index_of "$h")"
  fi
}

hcurl() {
  local h=$1
  shift
  on_host "$h" curl -fsS --max-time 5 "$@"
}

json() { python3 -c "import sys,json; d=json.load(sys.stdin); v=eval(sys.argv[1], {'d': d}); print(v if not isinstance(v, (dict, list)) else json.dumps(v))" "$1"; }

health()        { hcurl "$1" "$(url "$1" node)/healthz" | json "$2" 2>/dev/null || echo "?"; }
pd_status()     { hcurl "$1" "$(url "$1" pd)/status" | json "$2" 2>/dev/null || echo "?"; }
backup_health() { hcurl "$1" "$(url "$1" backup)/healthz" | json "$2" 2>/dev/null || echo "?"; }

sql() {
  local h=$1 q=$2
  on_host "$h" docker exec "$(container "$h" postgres)" psql -U saga -d saga -tAc "$q"
}

wait_until() {
  local what=$1 secs=$2
  shift 2
  local end=$((SECONDS + secs))
  until "$@" >/dev/null 2>&1; do
    ((SECONDS < end)) || return 1
    sleep 2
  done
}

check() {
  local what=$1 secs=$2
  shift 2
  if wait_until "$what" "$secs" "$@"; then pass "$what"; else fail "$what (not within ${secs}s)"; fi
}

leader() {
  local h
  for h in $CHAOS_HOSPITALS; do
    [[ "$(pd_status "$h" "d['role']")" == leader ]] && { echo "$h"; return; }
  done
  echo ""
}

peer_nats() { health "$1" "d['nats']['peers'].get('node-$2', {}).get('nats', 'missing')"; }

ping() {
  local from=$1 to=$2 jar api code id
  if [[ "$CHAOS_TARGET" == incus ]]; then jar=/tmp/chaos-$$.jar; else jar=$(mktemp); fi
  api="$(url "$from" node)/api/v1"
  id=$(
    hcurl "$from" -c "$jar" -b "$jar" -H 'content-type: application/json' \
      --data "{\"email\":\"$DEMO_EMAIL\",\"password\":\"$DEMO_PASSWORD\"}" "$api/auth/sign-in" >/dev/null &&
    code=$(hcurl "$from" -c "$jar" -b "$jar" "$api/dev/second-factor" | json "d['code']") &&
    hcurl "$from" -c "$jar" -b "$jar" -H 'content-type: application/json' --data "{\"code\":\"$code\"}" "$api/auth/second-factor" >/dev/null &&
    hcurl "$from" -c "$jar" -b "$jar" -H 'content-type: application/json' --data "{\"to\":\"node-$to\"}" "$api/dev/ping" | json "d['eventId']"
  ) || true
  on_host "$from" rm -f "$jar"
  [[ -n "$id" ]] && echo "$id"
}

delivered() { [[ "$(sql "$1" "SELECT count(*) FROM inbox WHERE event_id = '$2'")" == "1" ]]; }

dead_letters() { sql "$1" "SELECT count(*) FROM dead_letters"; }

all_healthy() {
  local h p
  for h in $CHAOS_HOSPITALS; do
    [[ "$(health "$h" "d['status']")" == ok ]] || return 1
    for p in $CHAOS_HOSPITALS; do
      [[ "$p" == "$h" ]] && continue
      [[ "$(peer_nats "$h" "$p")" == ok ]] || return 1
    done
  done
}

preflight() {
  say "preflight: every hospital healthy and reaching its peers"
  wait_until "stack healthy" 120 all_healthy || die "stack not healthy; fix it before running chaos (make status)"
  [[ -n "$(leader)" ]] || die "no PD leader"
  wait_until "every PD agrees on the leader" 60 pds_settled || die "PDs disagree on the leader or one is not answering"
}

pds_settled() {
  local l h
  l=$(leader)
  [[ -n "$l" ]] || return 1
  for h in $CHAOS_HOSPITALS; do
    [[ "$(pd_status "$h" "d['leader_node']")" == "node-$l" ]] || return 1
  done
}
