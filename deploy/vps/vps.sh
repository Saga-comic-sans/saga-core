#!/usr/bin/env bash
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
VPS=$ROOT/deploy/vps
OUT=$VPS/relay/out
APP=/opt/saga
PKI=$APP/deploy/vps/pki
IMAGES="saga/node:dev saga/pd:dev saga/migrate:dev saga/backup:dev saga/web:dev saga/ngrok:dev"
VPS_IP=${VPS_IP:-$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for (i = 1; i < NF; i++) if ($i == "src") print $(i + 1)}')}

usage() {
  cat <<'EOF'
Run on the VPS host as a member of incus-admin. Hospitals are letters: a b c d.

  vps.sh relay-tls               Let's Encrypt certificate for <ip>.sslip.io and node-a..d (run before relay-up)
  vps.sh relay-cert              private relay CA (only needed by 'build'; the relay itself serves Let's Encrypt)
  vps.sh build                   build every image inside hosp-a (raises its memory while building)
  vps.sh ship <h>                copy the images from hosp-a into hosp-<h>
  vps.sh relay-up                install and start ngrokd in the relay container
  vps.sh dns                     resolve *.saga to VPS_IP on every hospital bridge
  vps.sh push <h>                copy this checkout into hosp-<h>:/opt/saga
  vps.sh env <h> <name> <city> <lat> <lng>
                                 write hosp-<h>'s hospital.env (a bootstraps PD, the others join)
  vps.sh csr <h>                 make hosp-<h>'s intermediate key + CSR, copy the CSR to ~/node-<h>.csr
  vps.sh install <h> <bundle>    install an admission bundle signed on the laptop, issue the service certs
  vps.sh up <h>                  start hosp-<h>'s stack
  vps.sh down <h>                stop hosp-<h>'s stack (volumes kept)
  vps.sh admin-door              expose hosp-a's PD admin API on the VPS's 127.0.0.1:7441 (reach it over ssh -L)
  vps.sh status                  health of every hospital

VPS_IP defaults to the source address of the default route; override it with VPS_IP=...
EOF
}

die() { echo "vps: $*" >&2; exit 1; }
num() { case "$1" in a) echo 1 ;; b) echo 2 ;; c) echo 3 ;; d) echo 4 ;; *) die "hospital must be a, b, c or d (got '$1')" ;; esac; }
in_h() { local h=$1; shift; incus exec "hosp-$h" -- "$@"; }
domain() { echo "${VPS_IP//./-}.sslip.io"; }
push_text() {
  local dest=$1 mode=$2 tmp
  shift 2
  tmp=$(mktemp)
  printf '%s\n' "$@" > "$tmp"
  incus file push --mode "$mode" "$tmp" "$dest"
  rm -f "$tmp"
}
need_ip() { [[ -n "$VPS_IP" ]] || die "could not detect VPS_IP; run with VPS_IP=<public ip>"; }

relay_cert() {
  need_ip
  mkdir -p "$OUT"
  [[ -f "$OUT/ca.key" ]] || openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 825 \
    -subj "/CN=saga relay CA" -keyout "$OUT/ca.key" -out "$OUT/ca.crt" 2>/dev/null
  openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -subj "/CN=$VPS_IP" \
    -keyout "$OUT/relay.key" -out "$OUT/relay.csr" 2>/dev/null
  printf 'subjectAltName=IP:%s,DNS:%s,DNS:*.%s\nextendedKeyUsage=serverAuth\n' "$VPS_IP" "$(domain)" "$(domain)" > "$OUT/relay.ext"
  openssl x509 -req -in "$OUT/relay.csr" -CA "$OUT/ca.crt" -CAkey "$OUT/ca.key" -CAcreateserial \
    -days 825 -extfile "$OUT/relay.ext" -out "$OUT/relay.crt" 2>/dev/null
  chmod 600 "$OUT/ca.key" "$OUT/relay.key"
  echo "relay certificate for $VPS_IP and *.$(domain) in $OUT"
}

push() {
  local h=$1
  num "$h" >/dev/null
  tar -C "$ROOT" --exclude=.git --exclude=node_modules --exclude=deploy/pki/out --exclude=deploy/vps/pki \
    --exclude='deploy/vps/relay/out/*.key' \
    --exclude='.env' --exclude='.env.*' -cf - . \
    | in_h "$h" sh -c "mkdir -p $APP && tar -C $APP -xf -"
  echo "checkout copied into hosp-$h:$APP"
}

build() {
  [[ -f "$OUT/ca.crt" ]] || die "run 'vps.sh relay-cert' first (the tunnel client embeds the relay CA)"
  local mem
  mem=$(incus config get hosp-a limits.memory)
  incus config set hosp-a limits.memory=5GiB
  trap 'incus config set hosp-a limits.memory=${mem:-1536MiB}' RETURN
  push a
  in_h a sh -c "cd $APP && \
    docker build -t saga/node:dev -f backend/docker/node.Dockerfile backend && \
    docker build -t saga/pd:dev -f backend/docker/pd.Dockerfile backend && \
    docker build -t saga/migrate:dev -f backend/docker/migrate.Dockerfile backend && \
    docker build -t saga/backup:dev -f backend/docker/backup.Dockerfile backend && \
    docker build -t saga/web:dev -f deploy/docker/web.Dockerfile web && \
    docker build -t saga/ngrok:dev deploy/vps/relay"
  in_h a docker image ls --filter reference='saga/*'
}

ship() {
  local h=$1
  num "$h" >/dev/null
  [[ "$h" != a ]] || die "hosp-a already has the images"
  # shellcheck disable=SC2086
  in_h a docker save $IMAGES | in_h "$h" docker load
}

relay_tls() {
  need_ip
  local d live=/etc/letsencrypt/live/saga-relay tmp
  d=$(domain)
  command -v certbot >/dev/null || sudo apt-get install -y certbot
  incus config device remove relay http >/dev/null 2>&1 || true
  sudo certbot certonly --standalone --non-interactive --agree-tos --register-unsafely-without-email \
    --cert-name saga-relay --keep-until-expiring \
    -d "$d" -d "node-a.$d" -d "node-b.$d" -d "node-c.$d" -d "node-d.$d" || {
      incus config device add relay http proxy listen=tcp:0.0.0.0:80 connect=tcp:127.0.0.1:80 >/dev/null
      die "certbot failed (see above); the relay's port 80 is back"
    }
  incus config device add relay http proxy listen=tcp:0.0.0.0:80 connect=tcp:127.0.0.1:80 >/dev/null
  tmp=$(mktemp -d)
  sudo cp -L "$live/fullchain.pem" "$live/privkey.pem" "$tmp/"
  sudo chown "$(id -u)" "$tmp/fullchain.pem" "$tmp/privkey.pem"
  incus exec relay -- mkdir -p "$live"
  incus file push --mode 0644 "$tmp/fullchain.pem" "relay$live/fullchain.pem"
  incus file push --mode 0600 "$tmp/privkey.pem" "relay$live/privkey.pem"
  rm -rf "$tmp"
  echo "certificate for $d and node-a..d.$d installed in the relay (valid 90 days; rerun relay-tls then relay-up to renew)"
}

relay_up() {
  need_ip
  incus exec relay -- test -f /etc/letsencrypt/live/saga-relay/fullchain.pem || die "run 'vps.sh relay-tls' first"
  local bin
  bin=$(mktemp)
  in_h a docker run --rm --entrypoint cat saga/ngrok:dev /usr/local/bin/ngrokd > "$bin"
  incus file push --mode 0755 "$bin" relay/usr/local/bin/ngrokd.new
  incus exec relay -- mv -f /usr/local/bin/ngrokd.new /usr/local/bin/ngrokd
  rm -f "$bin"
  incus exec relay -- mkdir -p /etc/ngrokd
  push_text relay/etc/ngrokd/ngrokd.env 0644 "RELAY_DOMAIN=$(domain)"
  incus file push --mode 0644 "$VPS/relay/ngrokd.service" relay/etc/systemd/system/ngrokd.service
  incus exec relay -- systemctl daemon-reload
  incus exec relay -- systemctl enable ngrokd
  echo "restarting the relay container"
  incus restart relay --force
  sleep 6
  echo "ngrokd: $(incus exec relay -- systemctl is-active ngrokd)"
  incus exec relay -- sh -c 'journalctl -u ngrokd --no-pager -n 5 | cat'
}

dns() {
  need_ip
  local br
  for br in hospa hospb hospc hospd; do
    incus network set "$br" raw.dnsmasq "address=/saga/$VPS_IP"
  done
  echo "*.saga resolves to $VPS_IP on every hospital bridge (each hospital's own names stay local)"
}

write_env() {
  local h=$1 name=${2:?name} city=${3:?city} lat=${4:?lat} lng=${5:?lng} n bootstrap seeds pw
  need_ip
  n=$(num "$h")
  if [[ "$h" == a ]]; then bootstrap=true seeds=""; else bootstrap=false seeds="pd.node-a.saga:17001"; fi
  pw=$(openssl rand -hex 16)
  in_h "$h" sh -c "test ! -f $APP/deploy/vps/hospital.env" || die "hosp-$h already has a hospital.env; edit it in place"
  push_text "hosp-$h$APP/deploy/vps/hospital.env" 0600 \
    "NODE_ID=node-$h" "PROFILE_NAME=$name" "PROFILE_CITY=$city" "PROFILE_LAT=$lat" "PROFILE_LNG=$lng" \
    "RELAY_HOST=$(domain)" "PD_PORT=1700$n" "NATS_PORT=1400$n" "BACKUP_PORT=1900$n" \
    "PD_BOOTSTRAP=$bootstrap" "PD_SEEDS=$seeds" "POSTGRES_PASSWORD=$pw" "SAGA_DEMO=1" "DEV_ENDPOINTS=true"
  echo "hosp-$h: hospital.env written (node-$h, tunnels 1700$n/1400$n/1900$n, bootstrap=$bootstrap)"
}

csr() {
  local h=$1
  num "$h" >/dev/null
  in_h "$h" bash "$APP/deploy/pki/pki.sh" node-csr "node-$h" --node-dir "$PKI"
  incus file pull "hosp-$h$PKI/node-$h/ca.csr" "$HOME/node-$h.csr"
  echo "copy ~/node-$h.csr to the laptop and sign it there (deploy/vps/README.md, step 6)"
}

install_bundle() {
  local h=$1 bundle=${2:?bundle}
  num "$h" >/dev/null
  [[ -f "$bundle" ]] || die "$bundle: no such file"
  incus file push "$bundle" "hosp-$h/root/node-$h-admission.tar"
  in_h "$h" bash "$APP/deploy/pki/pki.sh" node-install "node-$h" "/root/node-$h-admission.tar" --node-dir "$PKI"
  in_h "$h" bash "$APP/deploy/pki/pki.sh" issue "node-$h" --node-dir "$PKI"
  in_h "$h" rm -f "/root/node-$h-admission.tar"
}

compose() {
  local h=$1
  shift
  num "$h" >/dev/null
  in_h "$h" sh -c "cd $APP/deploy/vps && docker compose -f hospital.yml --env-file hospital.env $*"
}

certs_ready() {
  local h=$1 f
  num "$h" >/dev/null
  for f in root.crt "node-$h/grpc.chain.crt" "node-$h/nats.chain.crt" "node-$h/pd.chain.crt" "node-$h/backup.chain.crt" "node-$h/backup.pub"; do
    in_h "$h" test -f "$PKI/$f" || die "hosp-$h has no $f yet: run 'vps.sh install $h <bundle>' before 'vps.sh up $h'"
  done
}

admin_door() {
  incus config device add hosp-a admin proxy listen=tcp:127.0.0.1:7441 connect=tcp:127.0.0.1:7443
  echo "on the laptop: ssh -N -L 7441:127.0.0.1:7441 saga@$VPS_IP, then https://127.0.0.1:7441 with the admin cert"
}

status() {
  local h n
  for h in a b c d; do
    incus info "hosp-$h" >/dev/null 2>&1 || continue
    n=$(in_h "$h" sh -c 'curl -fsS -m 3 http://127.0.0.1:8080/healthz 2>/dev/null' || true)
    if [[ -z "$n" ]]; then echo "hosp-$h: node not answering"; continue; fi
    echo "hosp-$h: $(echo "$n" | jq -c '{status, db, cluster: .cluster.source, peers: (.nats.peers | map_values(.nats))}')"
  done
  incus exec relay -- systemctl is-active ngrokd >/dev/null 2>&1 && echo "relay: ngrokd active" || echo "relay: ngrokd NOT active"
}

cmd=${1:-}
shift || true
case "$cmd" in
  relay-cert) relay_cert ;;
  relay-tls) relay_tls ;;
  build) build ;;
  ship) ship "${1:-}" ;;
  relay-up) relay_up ;;
  dns) dns ;;
  push) push "${1:-}" ;;
  env) write_env "${1:-}" "${2:-}" "${3:-}" "${4:-}" "${5:-}" ;;
  csr) csr "${1:-}" ;;
  install) install_bundle "${1:-}" "${2:-}" ;;
  up) certs_ready "${1:-}" && compose "${1:-}" up -d && compose "${1:-}" up -d --force-recreate --no-deps uplink ;;
  down) compose "${1:-}" down ;;
  admin-door) admin_door ;;
  status) status ;;
  *) usage; exit 1 ;;
esac
