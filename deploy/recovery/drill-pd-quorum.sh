#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"

SURVIVOR=${1:-${SURVIVOR:-node-a}}
S=$(node_letter "$SURVIVOR")
LOST=()
for h in a b c; do [[ "$h" != "$S" ]] && LOST+=("$h"); done

members_before=$(curl -fsS "localhost:708$(port_of "$S")/members" | json_get "sorted((m['node_id'], m['status']) for m in d['members'])")
revoked_before=$(curl -fsS "localhost:708$(port_of "$S")/members" | json_get "sorted(m['node_id'] for m in d['members'] if m['status'] == 'revoked')")

say "1. lose two voters for good: pd-${LOST[0]} and pd-${LOST[1]} (containers and data)"
for h in "${LOST[@]}"; do
  "${COMPOSE[@]}" rm -sf "pd-$h" >/dev/null
  docker volume rm -f "saga_pd-$h" >/dev/null
done

say "2. nodes keep messaging from their cached membership"
on_cache() { curl -fsS "localhost:808$(port_of "${LOST[0]}")/healthz" | json_get "d['cluster']['source'] == 'cache' and d['status'] == 'ok'" | grep -q True; }
wait_for "node-${LOST[0]} serves from its cache" 60 on_cache

say "3. pd recover on pd-$S: it becomes the only voter"
"${COMPOSE[@]}" stop "pd-$S" >/dev/null
"${COMPOSE[@]}" run --rm --no-deps -T --entrypoint /pd "pd-$S" recover
"${COMPOSE[@]}" up -d --no-deps --wait "pd-$S" >/dev/null
sole_leader() { curl -fsS "localhost:708$(port_of "$S")/status" | json_get "d['role'] == 'leader' and d['voters'] == ['node-$S']" | grep -q True; }
wait_for "pd-$S leads alone" 60 sole_leader

say "4. the lost members rejoin as learners with empty data, then promote back to 3 voters"
"${COMPOSE[@]}" up -d --no-deps --wait "pd-${LOST[0]}" "pd-${LOST[1]}" >/dev/null
learners() { curl -fsS "localhost:708$(port_of "$S")/status" | json_get "len(d['learners']) >= 2 and all(x in d['learners'] for x in ['node-${LOST[0]}','node-${LOST[1]}'])" | grep -q True; }
wait_for "both rejoin as learners" 120 learners
curl -fsS --cert "$(admin_cert).crt" --key "$(admin_cert).key" --cacert "$PKI_OUT/root.crt" \
  --resolve "pd.node-$S.saga:744$(port_of "$S"):127.0.0.1" -X POST \
  "https://pd.node-$S.saga:744$(port_of "$S")/members/node-${LOST[0]}/promote?with=node-${LOST[1]}" >/dev/null
three() { curl -fsS "localhost:708$(port_of "$S")/status" | json_get "len(d['voters']) == 3" | grep -q True; }
wait_for "3 voters again" 60 three

say "5. members and revocations intact"
members_after=$(curl -fsS "localhost:708$(port_of "$S")/members" | json_get "sorted((m['node_id'], m['status']) for m in d['members'])")
revoked_after=$(curl -fsS "localhost:708$(port_of "$S")/members" | json_get "sorted(m['node_id'] for m in d['members'] if m['status'] == 'revoked')")
[[ "$members_after" == "$members_before" ]] || die "members changed: $members_before -> $members_after"
[[ "$revoked_after" == "$revoked_before" ]] || die "revocations changed"

say "drill passed: pd-$S recovered alone, pd-${LOST[0]} and pd-${LOST[1]} rejoined, 3 voters, members and revocations intact"
