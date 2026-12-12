#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Run on the laptop that holds the offline root (never on the VPS).

  admit.sh <h> "<name>" <city> <lat> <lng>

  1. hosp-<h> on the VPS makes its own intermediate key and CSR (the key never leaves it)
  2. the CSR comes to this laptop; you compare the fingerprint and sign it with the root
  3. the bundle goes back; hosp-<h> installs it, issues its service certificates and starts

Environment: VPS (default saga@$VPS_IP), VPS_IP, ROOT_DIR (default ~/saga-root, created on first use).
Example: VPS_IP=189.105.62.56 deploy/vps/admit.sh d "CHU Tlemcen" Tlemcen 34.8828 -1.3167
EOF
}

[[ $# -eq 5 ]] || { usage; exit 1; }
h=$1 name=$2 city=$3 lat=$4 lng=$5
[[ "$h" =~ ^[a-d]$ ]] || { echo "admit: hospital must be a, b, c or d" >&2; exit 1; }
REPO=$(cd "$(dirname "$0")/../.." && pwd)
PKI=$REPO/deploy/pki/pki.sh
ROOT_DIR=${ROOT_DIR:-$HOME/saga-root}
VPS=${VPS:-saga@${VPS_IP:?set VPS_IP or VPS}}
node=node-$h

if [[ ! -f "$ROOT_DIR/root.key" ]]; then
  echo "==> no root in $ROOT_DIR: creating it (keep this folder off the VPS and backed up)"
  "$PKI" init-root --offline-dir "$ROOT_DIR"
  "$PKI" new-admin admin --offline-dir "$ROOT_DIR"
fi

echo "==> $node: settings and CSR on the VPS"
ssh "$VPS" "cd saga-core && deploy/vps/vps.sh env $h '$name' '$city' $lat $lng && deploy/vps/vps.sh csr $h"
scp -q "$VPS:$node.csr" "$ROOT_DIR/$node.csr"

echo "==> $node: compare this fingerprint with the one printed by the VPS above"
"$PKI" sign-node "$node" "$ROOT_DIR/$node.csr" --offline-dir "$ROOT_DIR" --force

scp -q "$ROOT_DIR/$node-admission.tar" "$VPS:$node-admission.tar"
echo "==> $node: install and start"
ssh "$VPS" "cd saga-core && deploy/vps/vps.sh install $h ~/$node-admission.tar && rm -f ~/$node-admission.tar ~/$node.csr && deploy/vps/vps.sh up $h && deploy/vps/vps.sh status"
echo "==> $node admitted: https://$node.${VPS_IP//./-}.sslip.io"
