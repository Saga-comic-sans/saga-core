#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"

NODE=${1:-${NODE:-node-b}}
H=$(node_letter "$NODE")
P=$(port_of "$H")

say "1. write known data on $NODE and wait until it is safe"
psql_on "$H" "CREATE TABLE IF NOT EXISTS drill_data(id int PRIMARY KEY, body text)" >/dev/null
psql_on "$H" "TRUNCATE drill_data; INSERT INTO drill_data SELECT g, md5(g::text || clock_timestamp()::text) FROM generate_series(1, 500) g" >/dev/null
WANT=$(psql_on "$H" "SELECT count(*) || ':' || md5(string_agg(id || body, ',' ORDER BY id)) FROM drill_data")
psql_on "$H" "SELECT pg_switch_wal()" >/dev/null
safe() { [[ "$(curl -fsS "localhost:918$P/healthz" | json_get 'd["backup"]["queue_size"]')" == 0 ]]; }
sleep 3
wait_for "$NODE's backups safe" 180 safe
say "   $WANT"

say "2. revoke $NODE's old intermediate"
pd_admin "/members/$NODE/revoke-intermediate" >/dev/null

say "3. destroy $NODE: containers, Postgres, PD, NATS, backups, certificates"
"${COMPOSE[@]}" rm -sf "node-$H" "web-$H" "nats-$H" "postgres-$H" "migrate-$H" "pd-$H" "backup-$H" \
  "certs-$H" "certs-pd-$H" "certs-backup-$H" >/dev/null
for v in pg pd nats nats-users backups cluster certs certs-pd certs-backup files; do
  docker volume rm -f "saga_$v-$H" >/dev/null
done
rm -rf "${PKI_OUT:?}/$NODE"

say "4. re-admit $NODE with a new identity (same node id, same offline age key)"
"$PKI" --node-dir "$PKI_OUT" new-node "$NODE" >/dev/null
"$PKI" --node-dir "$PKI_OUT" issue "$NODE" >/dev/null

say "5. recover $NODE"
"$HERE/recover.sh" "$NODE"

say "6. verify"
GOT=$(psql_on "$H" "SELECT count(*) || ':' || md5(string_agg(id || body, ',' ORDER BY id)) FROM drill_data")
[[ "$GOT" == "$WANT" ]] || die "restored data differs: want $WANT, got $GOT"
member_ok "$NODE" || die "$NODE is not approved and alive in PD"
jar=$(mktemp)
api=http://localhost:8081/api/v1
curl -fsS -c "$jar" -b "$jar" -H 'content-type: application/json' \
  --data '{"email":"yacine.haddad@chu-alger.dz","password":"saga-demo-2026"}' "$api/auth/sign-in" >/dev/null
code=$(curl -fsS -c "$jar" -b "$jar" "$api/dev/second-factor" | json_get 'd["code"]')
curl -fsS -c "$jar" -b "$jar" -H 'content-type: application/json' --data "{\"code\":\"$code\"}" "$api/auth/second-factor" >/dev/null
id=$(curl -fsS -c "$jar" -b "$jar" -H 'content-type: application/json' --data "{\"to\":\"$NODE\"}" "$api/dev/ping" | json_get 'd["eventId"]')
rm -f "$jar"
pinged() { [[ "$(psql_on "$H" "SELECT count(*) FROM inbox WHERE event_id = '$id'")" == 1 ]]; }
wait_for "ping node-a -> $NODE processed" 120 pinged
say "drill passed: data $GOT, $NODE approved and alive, ping $id received"
