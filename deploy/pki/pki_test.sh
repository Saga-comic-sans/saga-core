#!/usr/bin/env bash
set -euo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
REPO=$(cd "$HERE/../.." && pwd)
PKI="$HERE/pki.sh"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

pass=0
fail=0
ok()  { echo "  PASS $*"; pass=$((pass + 1)); }
bad() { echo "  FAIL $*"; fail=$((fail + 1)); }

expect_fail() {
  local what=$1
  shift
  if "$@" >"$TMP/last.log" 2>&1; then
    bad "$what (succeeded, expected a refusal)"
  else
    ok "$what: $(tail -1 "$TMP/last.log")"
  fi
}

NODE="$TMP/node-machine"
OFF="$TMP/offline-machine"
WIRE="$TMP/wire"
mkdir -p "$NODE" "$OFF" "$WIRE"
node_side()    { "$PKI" --node-dir "$NODE" --offline-dir "$TMP/never-used" "$@"; }
offline_side() { "$PKI" --offline-dir "$OFF" --node-dir "$TMP/never-used" "$@"; }

echo "1. two-machine admission flow"
offline_side init-root >/dev/null
node_side node-csr node-x >/dev/null
cp "$NODE/node-x/ca.csr" "$WIRE/"
offline_side sign-node node-x "$WIRE/ca.csr" --yes --out "$WIRE/node-x-admission.tar" >/dev/null
rm "$WIRE/ca.csr"
node_side node-install node-x "$WIRE/node-x-admission.tar" >/dev/null
node_side issue node-x >/dev/null
all_ok=1
for svc in grpc nats pd backup; do
  openssl verify -CAfile "$OFF/root.crt" -untrusted "$NODE/node-x/ca.crt" "$NODE/node-x/$svc.crt" >/dev/null 2>&1 || all_ok=0
done
[[ $all_ok -eq 1 ]] && ok "all service certs of node-x verify against the offline root" || bad "service cert verification"
cmp -s "$OFF/root.crt" "$NODE/root.crt" && ok "node received root.crt through the bundle" || bad "root.crt on the node"
[[ ! -e "$NODE/node-x/ca.csr" ]] && ok "CSR removed after install" || bad "CSR left on the node"
[[ ! -e "$TMP/never-used" ]] && ok "no command touched the other side's directory" || bad "a command wrote to the other side's directory"

echo "2. private keys stay where they belong"
[[ -f "$NODE/node-x/ca.key" ]] && ok "ca.key on the node" || bad "ca.key missing on the node"
[[ -z "$(find "$OFF" "$WIRE" -name 'ca.key')" ]] && ok "ca.key nowhere else" || bad "ca.key found off the node"
[[ -f "$OFF/root.key" ]] && ok "root.key on the offline machine" || bad "root.key missing offline"
[[ -z "$(find "$NODE" "$WIRE" -name 'root.key')" ]] && ok "root.key nowhere else" || bad "root.key found off the offline machine"
[[ -z "$(find "$NODE" "$WIRE" -name 'backup-*.key')" ]] && ok "no age private key outside the offline machine" || bad "age private key leaked"
if command -v age-keygen >/dev/null 2>&1 || command -v go >/dev/null 2>&1; then
  [[ -f "$OFF/backup-node-x.key" && -f "$NODE/node-x/backup.pub" ]] && ok "age key pair split: private offline, public on the node" || bad "age key pair"
else
  echo "  SKIP age key pair (neither age-keygen nor go installed)"
fi
bundle_entries=$(tar -tf "$WIRE/node-x-admission.tar" | sort | tr '\n' ' ')
case "$bundle_entries" in
  "ca.crt manifest.json root.crt " | "backup.pub ca.crt manifest.json root.crt ") ok "bundle holds only public files: $bundle_entries" ;;
  *) bad "bundle entries: $bundle_entries" ;;
esac
perms=$(find "$NODE" "$OFF" -name '*.key' -perm -044 | wc -l | tr -d ' ')
[[ "$perms" == 0 ]] && ok "private keys are not group/world readable" || bad "$perms readable private keys"

echo "3. refusals"
cp "$WIRE/node-x-admission.tar" "$WIRE/old.tar"
node_side node-csr node-x --force >/dev/null
expect_fail "bundle signed for a different CSR" node_side node-install node-x "$WIRE/old.tar"
node_side node-csr node-y >/dev/null
offline_side sign-node node-y "$NODE/node-y/ca.csr" --yes --out "$WIRE/node-y-admission.tar" >/dev/null
expect_fail "bundle for node-y installed as node-x" node_side node-install node-x "$WIRE/node-y-admission.tar"
expect_fail "sign-node twice without --force" offline_side sign-node node-y "$NODE/node-y/ca.csr" --yes --out "$WIRE/again.tar"
expect_fail "CSR subject for another node" offline_side sign-node node-z "$NODE/node-x/ca.csr" --yes --out "$WIRE/z.tar"
expect_fail "invalid node id" node_side node-csr Node_Bad
node_side node-csr node-w >/dev/null
expect_fail "sign-node without a terminal or --yes" offline_side sign-node node-w "$NODE/node-w/ca.csr" --out "$WIRE/w.tar" </dev/null
grep -q 'no terminal to confirm' "$TMP/last.log" && ok "refused for the missing confirmation" || bad "refused for another reason: $(tail -1 "$TMP/last.log")"
[[ ! -e "$WIRE/w.tar" ]] && ! offline_side offline-list | grep -q '^node-w ' && ok "nothing signed or logged without confirmation" || bad "signed without confirmation"
expect_fail "node-csr twice without --force" node_side node-csr node-y
mkdir -p "$TMP/evil" && tar -xf "$WIRE/node-y-admission.tar" -C "$TMP/evil" && echo x > "$TMP/evil/ca.key"
tar -C "$TMP/evil" -cf "$WIRE/evil.tar" ca.crt root.crt manifest.json ca.key
expect_fail "bundle with an unexpected file" node_side node-install node-y "$WIRE/evil.tar"
"$PKI" --offline-dir "$TMP/other-root" --node-dir "$TMP/never-used-2" init-root >/dev/null
"$PKI" --offline-dir "$TMP/other-root" --node-dir "$TMP/never-used-2" sign-node node-y "$NODE/node-y/ca.csr" --yes --out "$WIRE/other.tar" >/dev/null
expect_fail "bundle from another root" node_side node-install node-y "$WIRE/other.tar"
node_side node-install node-y "$WIRE/node-y-admission.tar" >/dev/null && ok "the genuine node-y bundle still installs" || bad "genuine bundle refused"
offline_side offline-list | grep -q '^node-y ' && ok "offline-list shows signed nodes" || bad "offline-list"

echo "4. PD seeds and admin certificates"
node_side node-csr node-s >/dev/null
cp "$NODE/node-s/ca.csr" "$WIRE/node-s.csr"
offline_side sign-node node-s "$WIRE/node-s.csr" --yes --seeds "pd.node-a.saga:7000, node-b=10.0.0.2:7000" --out "$WIRE/node-s.tar" >/dev/null
tar -tf "$WIRE/node-s.tar" | grep -qx seeds.json && ok "sign-node --seeds puts seeds.json in the bundle" || bad "seeds.json missing from the bundle"
node_side node-install node-s "$WIRE/node-s.tar" >/dev/null
[[ "$(cat "$NODE/node-s/seeds.json")" == '["pd.node-a.saga:7000","node-b=10.0.0.2:7000"]' ]] && ok "node-install installs seeds.json" || bad "installed seeds: $(cat "$NODE/node-s/seeds.json" 2>/dev/null)"
expect_fail "sign-node with an invalid seed" offline_side sign-node node-s "$WIRE/node-s.csr" --yes --force --seeds "10.0.0.9:7000" --out "$WIRE/bad-seed.tar"
grep -q "invalid seed" "$TMP/last.log" && ok "refused for the invalid seed" || bad "refused for another reason: $(tail -1 "$TMP/last.log")"
if command -v python3 >/dev/null 2>&1; then
  mkdir -p "$TMP/pd"
  printf '%s' '{"applied_index":9,"members":[{"addr":"pd.node-a.saga:7000","node_id":"node-a","profile":{"city":"Algiers"},"status":"approved"},{"addr":"pd.node-r.saga:7000","node_id":"node-r","status":"revoked"},{"addr":"10.0.0.3:7000","node_id":"node-c","status":"approved"}],"transfers":[]}' > "$TMP/pd/members"
  port=$((20000 + RANDOM % 20000))
  (cd "$TMP/pd" && exec python3 -m http.server "$port" --bind 127.0.0.1) >/dev/null 2>&1 &
  pd_pid=$!
  for _ in 1 2 3 4 5 6 7 8 9 10; do curl -fs "http://127.0.0.1:$port/members" >/dev/null 2>&1 && break; sleep 0.3; done
  offline_side sign-node node-s "$WIRE/node-s.csr" --yes --force --seeds-from "http://127.0.0.1:$port" --out "$WIRE/node-s-from.tar" >/dev/null
  kill "$pd_pid" 2>/dev/null || true
  wait "$pd_pid" 2>/dev/null || true
  [[ "$(tar -xOf "$WIRE/node-s-from.tar" seeds.json)" == '["node-a=pd.node-a.saga:7000","node-c=10.0.0.3:7000"]' ]] && ok "sign-node --seeds-from keeps the approved members of a running PD" || bad "seeds from PD: $(tar -xOf "$WIRE/node-s-from.tar" seeds.json 2>/dev/null)"
else
  echo "  SKIP --seeds-from (python3 not installed)"
fi
offline_side new-admin alice >/dev/null
adm="$OFF/admin/alice"
openssl verify -CAfile "$OFF/root.crt" "$adm.crt" >/dev/null 2>&1 && ok "admin cert signed by the root" || bad "admin cert does not verify"
openssl x509 -in "$adm.crt" -noout -ext subjectAltName | grep -q 'URI:spiffe://saga/admin/alice' && ok "admin cert carries spiffe://saga/admin/alice" || bad "admin SAN"
openssl x509 -in "$adm.crt" -noout -ext extendedKeyUsage | grep -q 'TLS Web Client Authentication' && ok "admin cert is client-auth only" || bad "admin EKU"
[[ -z "$(find "$NODE" "$WIRE" -name 'alice.key')" ]] && ok "admin key stays offline" || bad "admin key leaked"
expect_fail "new-admin with an invalid name" offline_side new-admin Bad_Name
expect_fail "new-admin twice without --force" offline_side new-admin alice

if command -v age-keygen >/dev/null 2>&1 || command -v go >/dev/null 2>&1; then
  offline_side backup-key node-y --out "$WIRE/node-y-backup.pub" >/dev/null
  grep -q '^age1' "$WIRE/node-y-backup.pub" && ok "backup-key writes the age public key" || bad "backup-key public key"
  [[ -f "$OFF/backup-node-y.key" && -z "$(find "$NODE" "$WIRE" -name 'backup-*.key')" ]] && ok "backup-key keeps the private key offline" || bad "backup-key private key placement"
  first=$(cat "$WIRE/node-y-backup.pub")
  offline_side backup-key node-y --out "$WIRE/again.pub" >/dev/null
  [[ "$(cat "$WIRE/again.pub")" == "$first" ]] && ok "backup-key reuses an existing key" || bad "backup-key replaced the key without --force"
fi

if command -v age-keygen >/dev/null 2>&1 || command -v go >/dev/null 2>&1; then
  key_before=$(cat "$OFF/backup-node-y.key")
  node_side node-csr node-y --force >/dev/null
  offline_side sign-node node-y "$NODE/node-y/ca.csr" --yes --force --out "$WIRE/node-y-readmit.tar" >/dev/null
  [[ "$(cat "$OFF/backup-node-y.key")" == "$key_before" ]] && ok "re-signing a node keeps its backup key" || bad "re-signing replaced the backup key"
  tar -xOf "$WIRE/node-y-readmit.tar" backup.pub | grep -q '^age1' && ok "re-admission bundle carries the backup public key" || bad "re-admission bundle backup.pub"
fi

echo "5. dev make targets"
DEV="$TMP/dev-out"
make -s -C "$REPO" certs PKI_OUT="$DEV" >/dev/null 2>&1 && ok "make certs" || bad "make certs"
before=$(for n in node-a node-b node-c; do openssl x509 -in "$DEV/$n/ca.crt" -noout -fingerprint -sha256; done)
make -s -C "$REPO" certs-node NODE=node-d PKI_OUT="$DEV" >/dev/null 2>&1 && ok "make certs-node NODE=node-d" || bad "make certs-node"
after=$(for n in node-a node-b node-c; do openssl x509 -in "$DEV/$n/ca.crt" -noout -fingerprint -sha256; done)
[[ "$before" == "$after" ]] && ok "node-a/b/c intermediates unchanged by adding node-d" || bad "existing intermediates changed"
openssl verify -CAfile "$DEV/root.crt" -untrusted "$DEV/node-d/ca.crt" "$DEV/node-d/grpc.crt" >/dev/null 2>&1 && ok "node-d certs verify" || bad "node-d certs"
expect_fail "make certs-node for an existing node" make -s -C "$REPO" certs-node NODE=node-d PKI_OUT="$DEV"
make -s -C "$REPO" certs PKI_OUT="$DEV" >/dev/null 2>&1 && ok "make certs again (idempotent)" || bad "make certs again"
make -s -C "$REPO" certs-clean PKI_OUT="$DEV" >/dev/null 2>&1 && [[ ! -e "$DEV" ]] && ok "make certs-clean" || bad "make certs-clean"

echo
echo "pki tests: $pass passed, $fail failed"
[[ $fail -eq 0 ]]
