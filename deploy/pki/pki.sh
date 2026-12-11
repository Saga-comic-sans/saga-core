#!/usr/bin/env bash
# ============================================================================
#  DEV ONLY - never use these keys outside local development.
#  The root key is a plain file in out/offline/, which only simulates offline
#  storage. Production keeps the root key on an air-gapped machine or a
#  hardware key (docs/pki-and-mtls.md).
# ============================================================================
#
# Per-node dev PKI: offline root CA -> one intermediate CA per node
# (name-constrained to <node>.saga) -> short-lived service certificates.
# Works for any node id; adding a node never touches existing nodes.
#
# Usage:
#   pki.sh init-root [--force]         root key (out/offline/root.key) + out/root.crt
#   pki.sh new-node <node> [--force]   node intermediate signed by the root + age key pair
#   pki.sh issue <node>                grpc, nats, pd, backup certs + chain files, verified
#   pki.sh renew <node>                reissue the service certs (keeps the intermediate)
#   pki.sh list                        expiry of every intermediate and service cert
#
# Output: deploy/pki/out/ (gitignored), or $PKI_OUT when set.
set -euo pipefail

OUT="${PKI_OUT:-$(cd "$(dirname "$0")" && pwd)/out}"
OFFLINE="$OUT/offline"
SERVICES=(grpc nats pd backup)
ROOT_DAYS=3650
NODE_DAYS=1825
SERVICE_DAYS=30

die() { echo "pki: $*" >&2; exit 1; }

check_node() {
  [[ "${1:-}" =~ ^node-[a-z0-9]+$ ]] || die "invalid node id '${1:-}' (expected ^node-[a-z0-9]+\$)"
}

# new_key <file>: ECDSA P-256 private key, readable by the owner only.
new_key() {
  (umask 077 && openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$1" 2>/dev/null)
  chmod 600 "$1"
}

serial() { echo "0x$(openssl rand -hex 16)"; }

expiry() { openssl x509 -in "$1" -noout -enddate | cut -d= -f2; }

init_root() {
  local force=${1:-}
  if [[ -f "$OUT/root.crt" && "$force" != "--force" ]]; then
    die "root already exists in $OUT (use --force to replace it; every node must then be re-admitted)"
  fi
  mkdir -p "$OFFLINE"
  chmod 700 "$OFFLINE"
  new_key "$OFFLINE/root.key"
  local cnf
  cnf=$(mktemp)
  cat > "$cnf" <<'EOF'
[req]
distinguished_name = dn
prompt = no
[dn]
CN = saga root CA
[root]
basicConstraints = critical, CA:true, pathlen:1
keyUsage = critical, keyCertSign, cRLSign
subjectKeyIdentifier = hash
EOF
  openssl req -x509 -new -key "$OFFLINE/root.key" -sha256 -days "$ROOT_DAYS" \
    -set_serial "$(serial)" -config "$cnf" -extensions root -out "$OUT/root.crt"
  rm -f "$cnf"
  echo "root: $OUT/root.crt (key in $OFFLINE/root.key)  [DEV ONLY]"
}

# new_age_key <node>: backup encryption key pair; skipped when age is missing.
new_age_key() {
  local node=$1
  if ! command -v age-keygen >/dev/null 2>&1; then
    echo "pki: age-keygen not found: skipping the backup encryption key for $node."
    echo "     Install age (https://age-encryption.org) and run 'pki.sh new-node $node --force' to create it."
    return 0
  fi
  rm -f "$OFFLINE/backup-$node.key"
  (umask 077 && age-keygen -o "$OFFLINE/backup-$node.key" 2>/dev/null)
  chmod 600 "$OFFLINE/backup-$node.key"
  age-keygen -y "$OFFLINE/backup-$node.key" > "$OUT/$node/backup.pub"
  echo "age:  $OUT/$node/backup.pub (private key in $OFFLINE/backup-$node.key)"
}

new_node() {
  local node=${1:-} force=${2:-}
  check_node "$node"
  [[ -f "$OUT/root.crt" && -f "$OFFLINE/root.key" ]] || die "no root yet: run 'pki.sh init-root' first"
  local dir="$OUT/$node"
  if [[ -f "$dir/ca.crt" && "$force" != "--force" ]]; then
    die "$node already has an intermediate (use --force to replace it)"
  fi
  mkdir -p "$dir"

  # Node side: the intermediate key never leaves the node; only the CSR does.
  new_key "$dir/ca.key"
  openssl req -new -key "$dir/ca.key" -subj "/CN=$node CA" -out "$dir/ca.csr"

  # Offline side: the root signs the CSR. Signing is the admission.
  local ext
  ext=$(mktemp)
  cat > "$ext" <<EOF
basicConstraints = critical, CA:true, pathlen:0
keyUsage = critical, keyCertSign, cRLSign
nameConstraints = critical, permitted;DNS:$node.saga
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid
EOF
  openssl x509 -req -in "$dir/ca.csr" -CA "$OUT/root.crt" -CAkey "$OFFLINE/root.key" \
    -set_serial "$(serial)" -sha256 -days "$NODE_DAYS" -extfile "$ext" -out "$dir/ca.crt" 2>/dev/null
  rm -f "$ext" "$dir/ca.csr"
  echo "node: $node intermediate $dir/ca.crt"
  if [[ "$force" == "--force" && -f "$dir/grpc.crt" ]]; then
    echo "pki: $node's service certs were signed by the old intermediate: run 'pki.sh issue $node'"
  fi

  new_age_key "$node"
}

issue() {
  local node=${1:-}
  check_node "$node"
  local dir="$OUT/$node"
  [[ -f "$dir/ca.crt" && -f "$dir/ca.key" ]] || die "$node has no intermediate: run 'pki.sh new-node $node' first"

  local svc name ext
  for svc in "${SERVICES[@]}"; do
    name="$svc.$node.saga"
    new_key "$dir/$svc.key"
    openssl req -new -key "$dir/$svc.key" -subj "/CN=$name" -out "$dir/$svc.csr"
    ext=$(mktemp)
    cat > "$ext" <<EOF
basicConstraints = critical, CA:false
keyUsage = critical, digitalSignature
extendedKeyUsage = serverAuth, clientAuth
subjectAltName = DNS:$name, URI:spiffe://saga/$node/$svc
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid
EOF
    openssl x509 -req -in "$dir/$svc.csr" -CA "$dir/ca.crt" -CAkey "$dir/ca.key" \
      -set_serial "$(serial)" -sha256 -days "$SERVICE_DAYS" -extfile "$ext" -out "$dir/$svc.crt" 2>/dev/null
    rm -f "$ext" "$dir/$svc.csr"
    cat "$dir/$svc.crt" "$dir/ca.crt" > "$dir/$svc.chain.crt"
  done

  verify "$node"
  echo "node: $node service certs issued (${SERVICES[*]}), valid $SERVICE_DAYS days"
}

# verify <node>: every service cert chains to the root through the node's intermediate.
verify() {
  local node=$1 dir="$OUT/$1" svc failed=0
  for svc in "${SERVICES[@]}"; do
    if ! openssl verify -CAfile "$OUT/root.crt" -untrusted "$dir/ca.crt" "$dir/$svc.crt" >/dev/null 2>&1; then
      echo "pki: verification FAILED for $dir/$svc.crt" >&2
      failed=1
    fi
  done
  [[ $failed -eq 0 ]] || die "$node: certificate verification failed"
}

list() {
  [[ -f "$OUT/root.crt" ]] || { echo "no root in $OUT"; return 0; }
  echo "root        $(expiry "$OUT/root.crt")"
  local dir node svc
  for dir in "$OUT"/node-*/; do
    [[ -f "$dir/ca.crt" ]] || continue
    node=$(basename "$dir")
    echo "$node"
    echo "  ca        $(expiry "$dir/ca.crt")"
    for svc in "${SERVICES[@]}"; do
      if [[ -f "$dir/$svc.crt" ]]; then
        printf '  %-9s %s\n' "$svc" "$(expiry "$dir/$svc.crt")"
      else
        printf '  %-9s %s\n' "$svc" "not issued"
      fi
    done
    if [[ -f "$dir/backup.pub" ]]; then echo "  age key   yes"; else echo "  age key   no"; fi
  done
}

cmd=${1:-}
shift || true
case "$cmd" in
  init-root) init_root "${1:-}" ;;
  new-node)  new_node "${1:-}" "${2:-}" ;;
  issue|renew) issue "${1:-}" ;;
  list)      list ;;
  *) sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'; exit 1 ;;
esac
