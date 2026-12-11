#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"

NODE=${1:-${NODE:-}}
H=$(node_letter "$NODE")
P=$(port_of "$H")

[[ -f "$PKI_OUT/$NODE/backup.chain.crt" ]] || die "$NODE has no backup certificate: re-admit it first (node-csr, sign-node, node-install, issue)"
KEY="$PKI_OUT/offline/backup-$NODE.key"
[[ -f "$KEY" ]] || die "no offline age key for $NODE ($KEY)"

say "step 3: only PD and the backup agent of $NODE run"
"${COMPOSE[@]}" rm -sf "node-$H" "web-$H" "nats-$H" "postgres-$H" "migrate-$H" >/dev/null 2>&1 || true
"${COMPOSE[@]}" up -d --no-deps --wait "certs-pd-$H" "pd-$H" "certs-backup-$H" "certs-$H" >/dev/null 2>&1 || true
"${COMPOSE[@]}" up -d --no-deps "backup-$H" >/dev/null

say "step 4: PD of $NODE rejoins through its seeds"
wait_for "$NODE approved and alive in PD" 180 member_ok "$NODE"
if [[ "$(member_field "$NODE" voter)" != True ]] && [[ "$(curl -fsS localhost:7081/status | json_get 'len(d["voters"])')" -lt 3 ]]; then
  say "promoting $NODE back to voter"
  pd_admin "/members/$NODE/promote" >/dev/null
fi
own_pd_lists_self() { curl -fsS "localhost:708$P/members" | json_get "[m for m in d['members'] if m['node_id'] == '$NODE' and m['status'] == 'approved'][0]['node_id']"; }
wait_for "$NODE's own PD has the cluster state, including its placement" 120 own_pd_lists_self
placement_known() { curl -fsS "localhost:708$P/backups" | json_get "d['backups']['$NODE']['replicas'] or exit(1)"; }
wait_for "$NODE's own PD knows its backup placement" 60 placement_known
say "   placement from PD: $(placement_known)"

say "step 5: restore $NODE's database from its replicas"
[[ -z "$(docker run --rm -v "saga_pg-$H:/d" alpine:3.22 ls -A /d 2>/dev/null)" ]] || die "saga_pg-$H is not empty; recover restores into an empty volume"
"${COMPOSE[@]}" run --rm --no-deps -T --entrypoint saga-restore \
  -v "saga_pg-$H:/var/lib/postgresql/data" "backup-$H" \
  --node "$NODE" --cert /certs/backup.chain.crt --key /certs/backup.key --root /certs/root.crt \
  --pd "http://pd.$NODE.saga:7080" --identity - ${TARGET_TIME:+--target-time "$TARGET_TIME"} < "$KEY" | tee "/tmp/saga-restore-$NODE.json"

say "step 6: start the rest of $NODE"
"${COMPOSE[@]}" up -d --wait >/dev/null
say "$NODE recovered"
