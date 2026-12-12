#!/usr/bin/env bash
set -euo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
REPO=$(cd "$HERE/../.." && pwd)
COMPOSE=(docker compose -f "$REPO/deploy/compose/docker-compose.yml")
PKI="$REPO/deploy/pki/pki.sh"
PKI_OUT="${PKI_OUT:-$REPO/deploy/pki/out}"

die() { echo "recovery: $*" >&2; exit 1; }
say() { echo "recovery: $*"; }

node_letter() {
  [[ "${1:-}" =~ ^node-([abc])$ ]] || die "NODE must be node-a, node-b or node-c on the dev stack"
  echo "${BASH_REMATCH[1]}"
}

port_of() { case "$1" in a) echo 1 ;; b) echo 2 ;; c) echo 3 ;; esac; }

wait_for() {
  local what=$1 secs=$2
  shift 2
  local end=$((SECONDS + secs))
  until "$@" >/dev/null 2>&1; do
    ((SECONDS < end)) || die "timed out after ${secs}s: $what"
    sleep 2
  done
}

json_get() { python3 -c "import sys,json; d=json.load(sys.stdin); print(eval(sys.argv[1], {'d': d}))" "$1"; }

admin_cert() {
  local dir="$PKI_OUT/offline/admin"
  [[ -f "$dir/recovery.crt" ]] || "$PKI" --node-dir "$PKI_OUT" new-admin recovery >/dev/null
  echo "$dir/recovery"
}

pd_admin() {
  local path=$1 body=${2:-}
  local a
  a=$(admin_cert)
  curl -fsS --cert "$a.crt" --key "$a.key" --cacert "$PKI_OUT/root.crt" \
    --resolve pd.node-a.saga:7441:127.0.0.1 -X POST -H 'content-type: application/json' \
    ${body:+--data "$body"} "https://pd.node-a.saga:7441$path"
}

member_field() {
  curl -fsS "http://localhost:7081/members" | python3 -c "
import sys, json
for m in json.load(sys.stdin)['members']:
    if m['node_id'] == sys.argv[1]:
        print(m[sys.argv[2]])
" "$1" "$2"
}

member_ok() { [[ "$(member_field "$1" status)" == approved && "$(member_field "$1" down)" == False ]]; }

psql_on() { docker exec "saga-postgres-$1" psql -U saga -d saga -tAc "$2"; }
