#!/usr/bin/env bash
set -euo pipefail

HOSPITALS=(a b c)
DAYS=825
OUT="$(cd "$(dirname "$0")" && pwd)/out"

NAMES=(nats-hub)
for h in "${HOSPITALS[@]}"; do NAMES+=("nats-$h"); done

if [[ -f "$OUT/ca.pem" && "${1:-}" != "--force" ]]; then
  echo "legacy certs already exist in $OUT (use --force to regenerate)"
  exit 0
fi
rm -f "$OUT/ca.pem" "$OUT/ca-key.pem" "$OUT/ca.srl"
for n in "${NAMES[@]}"; do rm -rf "${OUT:?}/$n"; done
mkdir -p "$OUT"

echo "==> [DEV ONLY] creating saga dev CA"
openssl ecparam -name prime256v1 -genkey -noout -out "$OUT/ca-key.pem"
openssl req -x509 -new -key "$OUT/ca-key.pem" -sha256 -days "$DAYS" \
  -subj "/O=saga-dev/CN=saga-dev-ca (DEV ONLY)" \
  -addext "basicConstraints=critical,CA:TRUE" \
  -addext "keyUsage=critical,keyCertSign,cRLSign" \
  -out "$OUT/ca.pem" 2>/dev/null

issue() {
  local name=$1 ou=$2 dir="$OUT/$1"
  mkdir -p "$dir"
  openssl ecparam -name prime256v1 -genkey -noout -out "$dir/key.pem"
  openssl req -new -key "$dir/key.pem" -subj "/O=saga-dev/OU=$ou/CN=$name" \
    -out "$dir/csr.pem" 2>/dev/null
  cat > "$dir/ext.cnf" <<EOF
basicConstraints=critical,CA:FALSE
keyUsage=critical,digitalSignature,keyEncipherment
extendedKeyUsage=serverAuth,clientAuth
subjectAltName=DNS:$name,DNS:saga-$name,DNS:localhost,IP:127.0.0.1
EOF
  openssl x509 -req -in "$dir/csr.pem" -CA "$OUT/ca.pem" -CAkey "$OUT/ca-key.pem" \
    -CAcreateserial -days "$DAYS" -sha256 -extfile "$dir/ext.cnf" \
    -out "$dir/cert.pem" 2>/dev/null
  cp "$OUT/ca.pem" "$dir/ca.pem"
  rm -f "$dir/csr.pem" "$dir/ext.cnf"
  chmod 0644 "$dir"/*.pem
  echo "    $name (OU=$ou)"
}

echo "==> issuing certificates"
issue nats-hub hub
for h in "${HOSPITALS[@]}"; do
  issue "nats-$h" "hospital_$h"
done
rm -f "$OUT/ca.srl"

echo "==> verifying chain"
for n in "${NAMES[@]}"; do
  openssl verify -CAfile "$OUT/ca.pem" "$OUT/$n/cert.pem" >/dev/null
done
echo "done: $OUT  [DEV ONLY]"
