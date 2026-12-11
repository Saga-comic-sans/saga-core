#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"

NODE=${1:-${NODE:-}}
NEW_OWNER=${2:-${NEW_OWNER:-node-a}}
[[ "$NODE" =~ ^node-[a-z0-9]+$ ]] || die "usage: drill-decommission.sh <node> [new-owner]"
[[ "$NODE" != "$NEW_OWNER" ]] || die "the new owner must be another node"
[[ "$(member_field "$NODE" status)" == approved ]] || die "$NODE is not an approved member"

holders_before=()
for h in a b c; do
  owner="node-$h"
  [[ "$owner" == "$NODE" ]] && continue
  if curl -fsS "localhost:918$(port_of "$h")/healthz" | json_get "'$NODE' in d['placement']['replicas']" | grep -q True; then
    holders_before+=("$owner")
  fi
done
say "1. $NODE holds backups for: ${holders_before[*]:-nobody}"

say "2. decommission $NODE, new owner $NEW_OWNER"
pd_admin "/members/$NODE/decommission" "{\"new_owner\":\"$NEW_OWNER\"}" >/dev/null

say "3. revocation everywhere"
fp=$(member_field "$NODE" ca_fingerprint)
for p in 1 2 3; do
  revoked_here() { [[ "$(curl -fsS "localhost:708$1/members" | json_get "[m['status'] for m in d['members'] if m['node_id'] == '$NODE'][0]")" == removed ]]; }
  wait_for "pd on port 708$p sees $NODE removed" 60 revoked_here "$p"
done
for h in a b c; do
  [[ "node-$h" == "$NODE" ]] && continue
  removed_row() { [[ "$(psql_on "$1" "SELECT count(*) FROM peers WHERE node_id = '$NODE' AND removed_at IS NOT NULL")" == 1 ]]; }
  wait_for "node-$h marks $NODE removed" 60 removed_row "$h"
done

say "4. ownership transfer applied once on every node"
for h in a b c; do
  [[ "node-$h" == "$NODE" ]] && continue
  transferred() { [[ "$(psql_on "$1" "SELECT count(*) FROM ownership_transfers WHERE from_node = '$NODE' AND to_node = '$NEW_OWNER'")" == 1 ]]; }
  wait_for "node-$h applies the transfer from $NODE" 60 transferred "$h"
done
sleep 20
for h in a b c; do
  [[ "node-$h" == "$NODE" ]] && continue
  n=$(psql_on "$h" "SELECT count(*) FROM ownership_transfers WHERE from_node = '$NODE'")
  [[ "$n" == 1 ]] || die "node-$h applied the transfer $n times"
done

say "5. backups $NODE held are re-replicated and RF is restored for every owner"
for h in a b c; do
  [[ "node-$h" == "$NODE" ]] && continue
  rf_ok() {
    curl -fsS "localhost:918$(port_of "$1")/healthz" | json_get "('$NODE' not in d['placement']['replicas']) and not d['placement']['under_replicated'] and len(d['placement']['replicas']) == d['placement']['rf'] and all(r['lag'] == 0 for r in d['backup']['replicas'].values())" | grep -q True
  }
  wait_for "node-$h has RF copies on current replicas" 180 rf_ok "$h"
done
say "drill passed: $NODE removed and revoked everywhere, transfer to $NEW_OWNER applied once, RF restored"
