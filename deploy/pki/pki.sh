#!/usr/bin/env bash
# ============================================================================
#  DEV ONLY by default - never use the dev keys outside local development.
#  In dev, the "offline machine" is just out/offline/ next to the node files.
#  For real nodes, run the node-side and offline-side commands on different
#  computers (docs/pki-and-mtls.md, "Production admission runbook").
# ============================================================================
#
# Per-node PKI: offline root CA -> one intermediate CA per node
# (name-constrained to <node>.saga) -> short-lived service certificates.
# Works for any node id; admitting a node never touches existing nodes.
# Only public files move between machines: the CSR, the admission bundle
# (intermediate cert, root cert, age public key, manifest).
#
# Offline side (root key, age private keys; --offline-dir):
#   pki.sh init-root                       root key + root.crt
#   pki.sh sign-node <node> <ca.csr>       sign a node CSR -> <node>-admission.tar
#   pki.sh offline-list                    nodes signed by this root (issued.json)
# Node side (intermediate key, service keys; --node-dir):
#   pki.sh node-csr <node>                 intermediate key + CSR, prints its fingerprint
#   pki.sh node-install <node> <bundle>    verify and install an admission bundle
#   pki.sh issue <node>                    grpc, nats, pd, backup certs + chain files
#   pki.sh renew <node>                    reissue the service certs
#   pki.sh list                            expiry of the root, intermediates, service certs
# Dev only (both sides on one machine):
#   pki.sh new-node <node>                 node-csr -> sign-node --yes -> node-install
#
# Options (anywhere on the line):
#   --node-dir <path>     node files (default deploy/pki/out, or $PKI_OUT)
#   --offline-dir <path>  offline files (default <node-dir>/offline)
#   --out <file>          sign-node: bundle path (default <offline-dir>/<node>-admission.tar)
#   --force               overwrite what a command would otherwise refuse to replace
#   --yes                 sign-node: skip the fingerprint confirmation
set -euo pipefail

SERVICES=(grpc nats pd backup)
ROOT_DAYS=3650
NODE_DAYS=1825
SERVICE_DAYS=30

NODE_DIR="${PKI_OUT:-$(cd "$(dirname "$0")" && pwd)/out}"
OFFLINE_DIR=""
BUNDLE_OUT=""
FORCE=""
YES=""

die() { echo "pki: $*" >&2; exit 1; }

usage() { sed -n '2,36p' "$0" | sed 's/^# \{0,1\}//'; }

args=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    --node-dir)      NODE_DIR=${2:?--node-dir needs a path}; shift 2 ;;
    --node-dir=*)    NODE_DIR=${1#*=}; shift ;;
    --offline-dir)   OFFLINE_DIR=${2:?--offline-dir needs a path}; shift 2 ;;
    --offline-dir=*) OFFLINE_DIR=${1#*=}; shift ;;
    --out)           BUNDLE_OUT=${2:?--out needs a path}; shift 2 ;;
    --out=*)         BUNDLE_OUT=${1#*=}; shift ;;
    --force)         FORCE=1; shift ;;
    --yes|-y)        YES=1; shift ;;
    -h|--help)       usage; exit 0 ;;
    --*)             die "unknown option $1" ;;
    *)               args+=("$1"); shift ;;
  esac
done
OFFLINE_DIR=${OFFLINE_DIR:-$NODE_DIR/offline}
set -- "${args[@]+"${args[@]}"}"

# ---------------------------------------------------------------- helpers

check_node() {
  [[ "${1:-}" =~ ^node-[a-z0-9]+$ ]] || die "invalid node id '${1:-}' (expected ^node-[a-z0-9]+\$)"
}

# new_key <file>: ECDSA P-256 private key, readable by the owner only.
new_key() {
  rm -f "$1"
  (umask 077 && openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$1" 2>/dev/null)
  chmod 600 "$1"
}

serial() { echo "0x$(openssl rand -hex 16)"; }

expiry() { openssl x509 -in "$1" -noout -enddate | cut -d= -f2; }

iso_date() { openssl x509 -in "$1" -noout "-$2" -dateopt iso_8601 | cut -d= -f2; }

# colon_hex: upper-case hex with colons, like openssl's certificate fingerprints.
colon_hex() { tr '[:lower:]' '[:upper:]' | sed 's/../&:/g; s/:$//'; }

csr_fingerprint() { openssl req -in "$1" -outform DER | openssl dgst -sha256 -r | cut -d' ' -f1 | colon_hex; }

crt_fingerprint() { openssl x509 -in "$1" -noout -fingerprint -sha256 | cut -d= -f2; }

abs_dir() { (cd "$1" 2>/dev/null && pwd) || echo "$1"; }

# dev_layout: the offline dir sits inside the node dir (one machine, dev).
dev_layout() {
  local node off
  node=$(abs_dir "$NODE_DIR")
  off=$(abs_dir "$OFFLINE_DIR")
  [[ "$off" == "$node"/* ]]
}

require_root() {
  [[ -f "$OFFLINE_DIR/root.key" ]] || die "no root key in $OFFLINE_DIR: run 'pki.sh init-root' on the offline machine"
  if [[ ! -f "$OFFLINE_DIR/root.crt" ]]; then
    # Older dev layout kept root.crt only next to the node files.
    if dev_layout && [[ -f "$NODE_DIR/root.crt" ]]; then
      cp "$NODE_DIR/root.crt" "$OFFLINE_DIR/root.crt"
    else
      die "no root.crt in $OFFLINE_DIR"
    fi
  fi
}

# ---------------------------------------------------------------- offline side

init_root() {
  if [[ -f "$OFFLINE_DIR/root.key" && -z "$FORCE" ]]; then
    die "root already exists in $OFFLINE_DIR (use --force to replace it; every node must then be re-admitted)"
  fi
  mkdir -p "$OFFLINE_DIR"
  chmod 700 "$OFFLINE_DIR"
  new_key "$OFFLINE_DIR/root.key"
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
  openssl req -x509 -new -key "$OFFLINE_DIR/root.key" -sha256 -days "$ROOT_DAYS" \
    -set_serial "$(serial)" -config "$cnf" -extensions root -out "$OFFLINE_DIR/root.crt"
  rm -f "$cnf"
  printf '[\n]\n' > "$OFFLINE_DIR/issued.json"
  echo "root: $OFFLINE_DIR/root.crt (key $OFFLINE_DIR/root.key)"
  echo "      fingerprint SHA256:$(crt_fingerprint "$OFFLINE_DIR/root.crt")"
  if dev_layout; then
    cp "$OFFLINE_DIR/root.crt" "$NODE_DIR/root.crt"
    echo "dev:  copied root.crt to $NODE_DIR/root.crt"
  else
    echo "      distribute root.crt (public) to every node"
  fi
}

# log_issue <node> <json-object>: replace or add the node's line in issued.json.
log_issue() {
  local node=$1 entry=$2 f="$OFFLINE_DIR/issued.json" kept=""
  if [[ -f "$f" ]]; then
    kept=$(grep '^  {"node":' "$f" | sed 's/,$//' | grep -v "^  {\"node\":\"$node\"," || true)
  fi
  {
    echo "["
    printf '%s\n%s\n' "$kept" "  $entry" | grep -v '^$' | sed '$!s/$/,/'
    echo "]"
  } > "$f.tmp"
  mv "$f.tmp" "$f"
}

already_signed() {
  [[ -f "$OFFLINE_DIR/issued.json" ]] && grep -q "^  {\"node\":\"$1\"," "$OFFLINE_DIR/issued.json"
}

sign_node() {
  local node=${1:-} csr=${2:-}
  check_node "$node"
  [[ -n "$csr" && -f "$csr" ]] || die "usage: pki.sh sign-node <node> <ca.csr>"
  require_root

  openssl req -in "$csr" -noout -verify >/dev/null 2>&1 || die "$csr: invalid CSR or signature"
  local subject
  subject=$(openssl req -in "$csr" -noout -subject -nameopt RFC2253)
  [[ "$subject" == "subject=CN=$node CA" ]] || die "$csr: subject is '${subject#subject=}', expected 'CN=$node CA'"
  if already_signed "$node" && [[ -z "$FORCE" ]]; then
    die "$node was already signed by this root (see issued.json; use --force to sign again)"
  fi

  local fp
  fp=$(csr_fingerprint "$csr")
  echo "CSR for $node"
  echo "  fingerprint SHA256:$fp"
  if [[ -z "$YES" ]]; then
    [[ -t 0 ]] || die "no terminal to confirm the fingerprint; compare it with the node operator and pass --yes"
    local answer
    read -r -p "Does this match the fingerprint the node operator read to you? [y/N] " answer
    [[ "$answer" == y || "$answer" == Y || "$answer" == yes ]] || die "not signed"
  fi

  local work ext
  work=$(mktemp -d)
  ext="$work/ext.cnf"
  cat > "$ext" <<EOF
basicConstraints = critical, CA:true, pathlen:0
keyUsage = critical, keyCertSign, cRLSign
nameConstraints = critical, permitted;DNS:$node.saga
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid
EOF
  openssl x509 -req -in "$csr" -CA "$OFFLINE_DIR/root.crt" -CAkey "$OFFLINE_DIR/root.key" \
    -set_serial "$(serial)" -sha256 -days "$NODE_DAYS" -extfile "$ext" -out "$work/ca.crt" 2>/dev/null
  rm -f "$ext"
  cp "$OFFLINE_DIR/root.crt" "$work/root.crt"

  # Backup encryption key pair: the private key never leaves the offline side.
  local backup_key=false files=(ca.crt root.crt manifest.json)
  if command -v age-keygen >/dev/null 2>&1; then
    rm -f "$OFFLINE_DIR/backup-$node.key"
    (umask 077 && age-keygen -o "$OFFLINE_DIR/backup-$node.key" 2>/dev/null)
    chmod 600 "$OFFLINE_DIR/backup-$node.key"
    age-keygen -y "$OFFLINE_DIR/backup-$node.key" > "$work/backup.pub"
    backup_key=true
    files+=(backup.pub)
  else
    echo "pki: age-keygen not found: no backup encryption key for $node."
    echo "     Install age (https://age-encryption.org) and run sign-node again with --force."
  fi

  local ca_fp not_before not_after issued_at
  ca_fp=$(crt_fingerprint "$work/ca.crt")
  not_before=$(iso_date "$work/ca.crt" startdate)
  not_after=$(iso_date "$work/ca.crt" enddate)
  issued_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  cat > "$work/manifest.json" <<EOF
{
  "node": "$node",
  "ca_fingerprint_sha256": "$ca_fp",
  "csr_fingerprint_sha256": "$fp",
  "not_before": "$not_before",
  "not_after": "$not_after",
  "issued_at": "$issued_at",
  "backup_key": $backup_key
}
EOF

  local bundle=${BUNDLE_OUT:-$OFFLINE_DIR/$node-admission.tar}
  mkdir -p "$(dirname "$bundle")"
  tar -C "$work" -cf "$bundle" "${files[@]}"
  rm -rf "$work"
  log_issue "$node" "{\"node\":\"$node\",\"ca_fingerprint_sha256\":\"$ca_fp\",\"not_after\":\"$not_after\",\"issued_at\":\"$issued_at\"}"
  echo "signed: $node, intermediate SHA256:$ca_fp, valid until $not_after"
  echo "bundle: $bundle (public: carry it to the node and run node-install)"
}

offline_list() {
  local f="$OFFLINE_DIR/issued.json"
  [[ -f "$OFFLINE_DIR/root.crt" ]] && echo "root  $(expiry "$OFFLINE_DIR/root.crt")  SHA256:$(crt_fingerprint "$OFFLINE_DIR/root.crt")"
  [[ -f "$f" ]] || { echo "no nodes signed yet ($f missing)"; return 0; }
  local line node fp until
  while IFS= read -r line; do
    node=$(printf '%s' "$line" | sed -E 's/.*"node":"([^"]*)".*/\1/')
    fp=$(printf '%s' "$line" | sed -E 's/.*"ca_fingerprint_sha256":"([^"]*)".*/\1/')
    until=$(printf '%s' "$line" | sed -E 's/.*"not_after":"([^"]*)".*/\1/')
    printf '%-10s until %s  SHA256:%s\n' "$node" "$until" "$fp"
  done < <(grep '^  {"node":' "$f")
}

# ---------------------------------------------------------------- node side

node_csr() {
  local node=${1:-}
  check_node "$node"
  local dir="$NODE_DIR/$node"
  if [[ -f "$dir/ca.key" && -z "$FORCE" ]]; then
    die "$node already has an intermediate key in $dir (use --force to replace it)"
  fi
  mkdir -p "$dir"
  new_key "$dir/ca.key"
  openssl req -new -key "$dir/ca.key" -subj "/CN=$node CA" -out "$dir/ca.csr"
  echo "csr:  $dir/ca.csr (public: send it to the admins; ca.key stays here)"
  echo "      fingerprint SHA256:$(csr_fingerprint "$dir/ca.csr")"
  if [[ -f "$dir/ca.crt" ]]; then
    echo "pki: the old ca.crt no longer matches ca.key: install a new admission bundle"
  fi
}

node_install() {
  local node=${1:-} bundle=${2:-}
  check_node "$node"
  [[ -n "$bundle" && -f "$bundle" ]] || die "usage: pki.sh node-install <node> <bundle.tar>"
  local dir="$NODE_DIR/$node"
  [[ -f "$dir/ca.key" ]] || die "$node has no intermediate key in $dir: run 'pki.sh node-csr $node' first"

  # Only the known, flat file names may be in the bundle.
  local entry
  while IFS= read -r entry; do
    case "$entry" in
      ca.crt|root.crt|manifest.json|backup.pub) ;;
      *) die "$bundle: unexpected entry '$entry'" ;;
    esac
  done < <(tar -tf "$bundle")

  local work
  work=$(mktemp -d)
  tar -xf "$bundle" -C "$work"
  local f
  for f in ca.crt root.crt manifest.json; do
    [[ -f "$work/$f" && ! -L "$work/$f" ]] || { rm -rf "$work"; die "$bundle: missing or not a regular file: $f"; }
  done

  local problem=""
  if ! grep -q "\"node\": \"$node\"" "$work/manifest.json"; then
    problem="the manifest is for another node"
  elif ! cmp -s <(openssl x509 -in "$work/ca.crt" -noout -pubkey) <(openssl pkey -in "$dir/ca.key" -pubout); then
    problem="ca.crt was not signed for this node's ca.key"
  elif ! openssl verify -CAfile "$work/root.crt" "$work/ca.crt" >/dev/null 2>&1; then
    problem="ca.crt does not chain to the bundled root.crt"
  elif [[ "$(openssl x509 -in "$work/ca.crt" -noout -subject -nameopt RFC2253)" != "subject=CN=$node CA" ]]; then
    problem="ca.crt subject is not 'CN=$node CA'"
  elif ! openssl x509 -in "$work/ca.crt" -noout -ext basicConstraints | grep -q 'CA:TRUE, pathlen:0'; then
    problem="ca.crt is not a CA with pathlen:0"
  elif [[ "$(openssl x509 -in "$work/ca.crt" -noout -ext nameConstraints | grep -E '^ +(DNS|IP|email|URI|DirName|othername):' | tr -d ' ')" != "DNS:$node.saga" ]]; then
    problem="ca.crt name constraint is not exactly 'permitted DNS:$node.saga'"
  elif ! grep -q "\"ca_fingerprint_sha256\": \"$(crt_fingerprint "$work/ca.crt")\"" "$work/manifest.json"; then
    problem="the manifest fingerprint does not match ca.crt"
  elif [[ -f "$NODE_DIR/root.crt" && -z "$FORCE" ]] && ! cmp -s "$NODE_DIR/root.crt" "$work/root.crt"; then
    problem="the bundled root.crt differs from $NODE_DIR/root.crt (use --force to replace the root)"
  fi
  if [[ -n "$problem" ]]; then
    rm -rf "$work"
    die "refusing $bundle for $node: $problem"
  fi

  cp "$work/ca.crt" "$dir/ca.crt"
  cp "$work/root.crt" "$NODE_DIR/root.crt"
  if [[ -f "$work/backup.pub" && ! -L "$work/backup.pub" ]]; then
    cp "$work/backup.pub" "$dir/backup.pub"
  fi
  rm -rf "$work" "$dir/ca.csr"
  echo "node: $node intermediate installed ($dir/ca.crt); next: pki.sh issue $node"
}

issue() {
  local node=${1:-}
  check_node "$node"
  local dir="$NODE_DIR/$node"
  [[ -f "$dir/ca.crt" && -f "$dir/ca.key" ]] || die "$node has no intermediate: run node-csr and node-install (dev: new-node) first"
  [[ -f "$NODE_DIR/root.crt" ]] || die "no root.crt in $NODE_DIR"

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
  local node=$1 dir="$NODE_DIR/$1" svc failed=0
  for svc in "${SERVICES[@]}"; do
    if ! openssl verify -CAfile "$NODE_DIR/root.crt" -untrusted "$dir/ca.crt" "$dir/$svc.crt" >/dev/null 2>&1; then
      echo "pki: verification FAILED for $dir/$svc.crt" >&2
      failed=1
    fi
  done
  [[ $failed -eq 0 ]] || die "$node: certificate verification failed"
}

list() {
  [[ -f "$NODE_DIR/root.crt" ]] || { echo "no root.crt in $NODE_DIR"; return 0; }
  echo "root        $(expiry "$NODE_DIR/root.crt")"
  local dir node svc
  for dir in "$NODE_DIR"/node-*/; do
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

# ---------------------------------------------------------------- dev

new_node() {
  local node=${1:-}
  check_node "$node"
  dev_layout || die "new-node is dev only: it needs the offline dir inside the node dir"
  local dir="$NODE_DIR/$node"
  if [[ -f "$dir/ca.crt" && -z "$FORCE" ]]; then
    die "$node already has an intermediate (use --force to replace it)"
  fi
  require_root
  local had_certs=""
  [[ -f "$dir/grpc.crt" ]] && had_certs=1
  FORCE=1 node_csr "$node" >/dev/null
  FORCE=1 YES=1 BUNDLE_OUT="$OFFLINE_DIR/$node-admission.tar" sign_node "$node" "$dir/ca.csr" | grep -v '^  fingerprint\|^CSR for' || true
  [[ -f "$OFFLINE_DIR/$node-admission.tar" ]] || die "$node: signing failed"
  node_install "$node" "$OFFLINE_DIR/$node-admission.tar"
  if [[ -n "$had_certs" ]]; then
    echo "pki: $node's service certs were signed by the old intermediate: run 'pki.sh issue $node'"
  fi
}

cmd=${1:-}
shift || true
case "$cmd" in
  init-root)    init_root ;;
  sign-node)    sign_node "${1:-}" "${2:-}" ;;
  offline-list) offline_list ;;
  node-csr)     node_csr "${1:-}" ;;
  node-install) node_install "${1:-}" "${2:-}" ;;
  issue|renew)  issue "${1:-}" ;;
  list)         list ;;
  new-node)     new_node "${1:-}" ;;
  *)            usage; exit 1 ;;
esac
