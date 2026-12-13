certs_missing() {
  local h=$1 f
  for f in root.crt "node-$h/grpc.chain.crt" "node-$h/nats.chain.crt" "node-$h/pd.chain.crt" "node-$h/backup.chain.crt" "node-$h/backup.pub"; do
    in_h "$h" test -f "$PKI/$f" || { echo "$f"; return; }
  done
}

certs_ready() {
  local h=$1 m
  num "$h" >/dev/null
  m=$(certs_missing "$h")
  [[ -z "$m" ]] || die "hosp-$h has no $m yet: admit it first (deploy/vps/admit.sh on the laptop)"
}

#!/usr/bin/env bash
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
VPS=$ROOT/deploy/vps
APP=/opt/saga
PKI=$APP/deploy/vps/pki
SAGA_IMAGES_SET=${SAGA_IMAGES:+1}
SAGA_IMAGES=${SAGA_IMAGES:-saga}
SAGA_TAG=${SAGA_TAG:-dev}
HOSPITALS=${HOSPITALS:-"a b c"}
SERVICES="node pd migrate backup web ngrok trainer"
VPS_IP=${VPS_IP:-$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for (i = 1; i < NF; i++) if ($i == "src") print $(i + 1)}')}

usage() {
  cat <<'EOF'
Run on the VPS host as a member of incus-admin. Hospitals are letters: a b c d.

One-time host setup (idempotent, safe to rerun):
  vps.sh bootstrap               packages, swap, firewall, Incus, bridges, isolation, relay + hospitals, DNS, TLS
  vps.sh add-hospital <h>        create hosp-<h> (container, Docker, local door) on its own bridge

Every deploy (what the GitHub workflow runs):
  vps.sh deploy [tag]            pull SAGA_IMAGES/*:tag into each admitted hospital and restart them one at a
                                 time, each healthy before the next (GHCR_USER + GHCR_TOKEN log in to ghcr.io)

Admitting a hospital (the laptop runs deploy/vps/admit.sh, which calls these):
  vps.sh env <h> <name> <city> <lat> <lng>
  vps.sh csr <h>                 intermediate key + CSR inside hosp-<h>; the CSR lands in ~/node-<h>.csr
  vps.sh install <h> <bundle>    install the bundle signed on the laptop, issue the service certificates

Pieces:
  vps.sh relay-tls               Let's Encrypt certificate for <ip>.sslip.io and node-a..d
  vps.sh relay-up                install and (re)start ngrokd from the ngrok image in hosp-a
  vps.sh dns                     resolve *.saga to VPS_IP on every hospital bridge
  vps.sh build                   build every image inside hosp-a instead of pulling (no registry)
  vps.sh ship <h>                copy locally built images from hosp-a into hosp-<h>
  vps.sh push <h>                copy this checkout into hosp-<h>:/opt/saga
  vps.sh up <h> | down <h>       start or stop hosp-<h>'s stack (volumes kept)
  vps.sh secret NAME             set NAME in every admitted hospital's settings, value read from stdin (keys stay out of history)
  vps.sh admin-door              hosp-a's PD admin API on the VPS's 127.0.0.1:7441 (reach it with ssh -L)
  vps.sh status                  health of every hospital and the relay

Environment: VPS_IP (default: source address of the default route), HOSPITALS (default "a b c"),
SAGA_IMAGES (default saga, CI uses ghcr.io/<owner>/<repo>), SAGA_TAG (default dev).
EOF
}

say() { echo "==> $*"; }
die() { echo "vps: $*" >&2; exit 1; }
num() { case "$1" in a) echo 1 ;; b) echo 2 ;; c) echo 3 ;; d) echo 4 ;; *) die "hospital must be a, b, c or d (got '$1')" ;; esac; }
in_h() { local h=$1; shift; incus exec "hosp-$h" -- "$@"; }
domain() { echo "${VPS_IP//./-}.sslip.io"; }
need_ip() { [[ -n "$VPS_IP" ]] || die "could not detect VPS_IP; run with VPS_IP=<public ip>"; }
exists() { incus info "$1" >/dev/null 2>&1; }
push_text() {
  local dest=$1 mode=$2 tmp
  shift 2
  tmp=$(mktemp)
  printf '%s\n' "$@" > "$tmp"
  incus file push --mode "$mode" "$tmp" "$dest"
  rm -f "$tmp"
}
proxy() {
  local inst=$1 name=$2 listen=$3 connect=$4
  incus config device show "$inst" | grep -q "^$name:" && return
  incus config device add "$inst" "$name" proxy "listen=tcp:$listen" "connect=tcp:$connect" >/dev/null
}

host_setup() {
  say "host packages, swap and firewall"
  sudo apt-get update -qq
  sudo apt-get install -y -qq chrony nftables jq curl certbot incus >/dev/null
  if ! swapon --show | grep -q /swapfile; then
    sudo fallocate -l 4G /swapfile && sudo chmod 600 /swapfile && sudo mkswap /swapfile >/dev/null && sudo swapon /swapfile
    grep -q '^/swapfile' /etc/fstab || echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab >/dev/null
  fi
  systemctl is-active --quiet docker 2>/dev/null && sudo systemctl disable --now docker.service docker.socket containerd.service
  local p br
  sudo ufw default deny incoming >/dev/null
  sudo ufw default allow outgoing >/dev/null
  for p in 22 80 443 4443 17001:17004 14001:14004 19001:19004 3001:3004; do sudo ufw allow "$p/tcp" >/dev/null; done
  for br in relaybr hospa hospb hospc hospd; do
    sudo ufw allow in on "$br" >/dev/null
    sudo ufw route allow in on "$br" >/dev/null
    sudo ufw route allow out on "$br" >/dev/null
  done
  sudo ufw --force enable >/dev/null
  id -nG | grep -qw incus-admin || die "add yourself to incus-admin (sudo adduser $USER incus-admin), log in again, rerun"
}

incus_setup() {
  say "Incus: storage, bridges, hospital profile"
  incus storage show default >/dev/null 2>&1 || incus admin init --minimal
  local n=10 br
  for br in relaybr hospa hospb hospc hospd; do
    incus network show "$br" >/dev/null 2>&1 || incus network create "$br" "ipv4.address=10.$n.0.1/24" ipv4.nat=true ipv6.address=none >/dev/null
    n=$((n + 1))
  done
  if ! incus profile show hospital >/dev/null 2>&1; then
    incus profile create hospital >/dev/null
    incus profile set hospital security.nesting=true security.syscalls.intercept.mknod=true \
      security.syscalls.intercept.setxattr=true limits.cpu=2 limits.memory=1536MiB
    incus profile device add hospital root disk path=/ pool=default size=20GiB >/dev/null
  fi
}

isolation() {
  say "isolation: no direct traffic between saga bridges"
  local all="relaybr hospa hospb hospc hospd" rules="" b o others
  for b in $all; do
    others=""
    for o in $all; do [[ "$o" == "$b" ]] || others+="\"$o\", "; done
    rules+="    iifname \"$b\" oifname { ${others%, } } drop"$'\n'
  done
  sudo mkdir -p /etc/nftables.d
  printf 'table inet saga_isolation {\n  chain forward {\n    type filter hook forward priority -10; policy accept;\n%s  }\n}\n' "$rules" \
    | sudo tee /etc/nftables.d/saga-isolation.nft >/dev/null
  sudo nft delete table inet saga_isolation 2>/dev/null || true
  sudo nft -f /etc/nftables.d/saga-isolation.nft
  grep -q nftables.d /etc/nftables.conf || echo 'include "/etc/nftables.d/*.nft"' | sudo tee -a /etc/nftables.conf >/dev/null
  sudo systemctl enable --quiet nftables
}

prefer_ipv4() {
  incus exec "$1" -- sh -c 'echo "Acquire::ForceIPv4 \"true\";" > /etc/apt/apt.conf.d/99ipv4
    grep -q "^precedence ::ffff:0:0/96" /etc/gai.conf 2>/dev/null || echo "precedence ::ffff:0:0/96 100" >> /etc/gai.conf'
}

wait_net() {
  local i
  for i in $(seq 30); do
    incus exec "$1" -- getent ahostsv4 archive.ubuntu.com >/dev/null 2>&1 && return
    sleep 2
  done
  die "$1 has no network after 60s"
}

relay_container() {
  exists relay || { say "creating relay"; incus launch images:ubuntu/24.04 relay --network relaybr -c limits.memory=256MiB >/dev/null; }
  wait_net relay
  prefer_ipv4 relay
  proxy relay control 0.0.0.0:4443 127.0.0.1:4443
  proxy relay http 0.0.0.0:80 127.0.0.1:80
  proxy relay https 0.0.0.0:443 127.0.0.1:443
  proxy relay pd 0.0.0.0:17001-17004 127.0.0.1:17001-17004
  proxy relay nats 0.0.0.0:14001-14004 127.0.0.1:14001-14004
  proxy relay backup 0.0.0.0:19001-19004 127.0.0.1:19001-19004
}

add_hospital() {
  local h=$1 n
  n=$(num "$h")
  exists "hosp-$h" || { say "creating hosp-$h"; incus launch images:ubuntu/24.04 "hosp-$h" --profile default --profile hospital --network "hosp$h" >/dev/null; }
  wait_net "hosp-$h"
  prefer_ipv4 "hosp-$h"
  in_h "$h" sh -c 'command -v docker >/dev/null || curl -fsSL https://get.docker.com | sh >/dev/null'
  proxy "hosp-$h" door "0.0.0.0:300$n" 127.0.0.1:3000
  in_h "$h" mkdir -p "$APP/deploy/vps"
  say "hosp-$h ready (local door on port 300$n)"
}

bootstrap() {
  need_ip
  host_setup
  incus_setup
  isolation
  relay_container
  local h
  for h in $HOSPITALS; do add_hospital "$h"; done
  dns
  incus exec relay -- test -f /etc/letsencrypt/live/saga-relay/fullchain.pem || relay_tls
  say "bootstrap done. Next: run the GitHub 'Deploy to VPS' workflow (or 'vps.sh build' + 'vps.sh relay-up'), then admit each hospital from the laptop with deploy/vps/admit.sh"
}

push() {
  local h=$1
  num "$h" >/dev/null
  tar -C "$ROOT" --exclude=.git --exclude=node_modules --exclude=deploy/pki/out --exclude=deploy/vps/pki \
    --exclude=deploy/vps/relay/out --exclude='.env' --exclude='.env.*' -cf - . \
    | in_h "$h" sh -c "mkdir -p $APP && tar -C $APP -xf -"
}

set_env() {
  local h=$1 key=$2 value=$3 f=$APP/deploy/vps/hospital.env
  in_h "$h" sh -c "grep -q '^$key=' $f && sed -i 's|^$key=.*|$key=$value|' $f || echo '$key=$value' >> $f"
}

has_env() { in_h "$1" test -f "$APP/deploy/vps/hospital.env" 2>/dev/null; }

wait_healthy() {
  local h=$1 i s
  for i in $(seq 60); do
    s=$(in_h "$h" docker inspect -f '{{.State.Health.Status}}' node 2>/dev/null || true)
    [[ "$s" == healthy ]] && return
    sleep 3
  done
  die "hosp-$h's node is not healthy after 3 minutes (last: ${s:-none}); stopping the rollout here"
}

deploy() {
  local tag=${1:-$SAGA_TAG} h
  SAGA_TAG=$tag
  say "deploying $SAGA_IMAGES/*:$tag"
  for h in a b c d; do
    exists "hosp-$h" || continue
    has_env "$h" || { say "hosp-$h: not admitted yet, skipping"; continue; }
    say "hosp-$h"
    push "$h"
    set_env "$h" SAGA_IMAGES "$SAGA_IMAGES"
    set_env "$h" SAGA_TAG "$tag"
    if [[ -n "${GHCR_TOKEN:-}" ]]; then
      printf '%s' "$GHCR_TOKEN" | in_h "$h" docker login ghcr.io -u "${GHCR_USER:?GHCR_USER}" --password-stdin >/dev/null
    fi
    compose "$h" pull --quiet
    in_h "$h" docker pull -q "$SAGA_IMAGES/trainer:$tag" >/dev/null 2>&1 \
      || say "hosp-$h: no trainer image for $tag in the registry; federated learning stays off there"
    if [[ -z "$(certs_missing "$h")" ]]; then
      up "$h"
      wait_healthy "$h"
      say "hosp-$h healthy on $tag"
      prune_images "$h" "$tag"
    else
      say "hosp-$h: images pulled; not started (no certificates yet)"
    fi
    [[ -n "${GHCR_TOKEN:-}" ]] && in_h "$h" docker logout ghcr.io >/dev/null 2>&1 || true
  done
  if [[ "${DEPLOY_RELAY:-0}" == 1 ]] || ! incus exec relay -- test -x /usr/local/bin/ngrokd; then relay_up; fi
  status
}

# prune_images drops the saga images of every other tag in hosp-<h>, then dangling layers. A plain
# `docker image prune -a` would also drop the trainer image, which only runs on demand.
prune_images() {
  local h=$1 tag=$2
  in_h "$h" sh -c "docker image ls --format '{{.Repository}}:{{.Tag}}' | grep '^$SAGA_IMAGES/' | grep -v ':$tag\$' | xargs -r docker rmi >/dev/null 2>&1; docker image prune -f >/dev/null" || true
}

build() {
  local mem
  mem=$(incus config get hosp-a limits.memory)
  incus config set hosp-a limits.memory=5GiB
  trap 'incus config set hosp-a limits.memory=${mem:-1536MiB}' RETURN
  push a
  in_h a sh -c "cd $APP && \
    docker build -t $SAGA_IMAGES/node:$SAGA_TAG -f backend/docker/node.Dockerfile backend && \
    docker build -t $SAGA_IMAGES/pd:$SAGA_TAG -f backend/docker/pd.Dockerfile backend && \
    docker build -t $SAGA_IMAGES/migrate:$SAGA_TAG -f backend/docker/migrate.Dockerfile backend && \
    docker build -t $SAGA_IMAGES/backup:$SAGA_TAG -f backend/docker/backup.Dockerfile backend && \
    docker build -t $SAGA_IMAGES/web:$SAGA_TAG -f deploy/docker/web.Dockerfile web && \
    docker build -t $SAGA_IMAGES/trainer:$SAGA_TAG trainer && \
    docker build -t $SAGA_IMAGES/ngrok:$SAGA_TAG deploy/vps/relay"
}

ship() {
  local h=$1 s images=""
  num "$h" >/dev/null
  running_images
  [[ "$h" != a ]] || die "hosp-a already has the images"
  for s in $SERVICES; do images+=" $SAGA_IMAGES/$s:$SAGA_TAG"; done
  # shellcheck disable=SC2086
  in_h a docker save $images | in_h "$h" docker load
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
      proxy relay http 0.0.0.0:80 127.0.0.1:80
      die "certbot failed (see above); the relay's port 80 is back"
    }
  proxy relay http 0.0.0.0:80 127.0.0.1:80
  tmp=$(mktemp -d)
  sudo cp -L "$live/fullchain.pem" "$live/privkey.pem" "$tmp/"
  sudo chown "$(id -u)" "$tmp/fullchain.pem" "$tmp/privkey.pem"
  incus exec relay -- mkdir -p "$live"
  incus file push --mode 0644 "$tmp/fullchain.pem" "relay$live/fullchain.pem"
  incus file push --mode 0600 "$tmp/privkey.pem" "relay$live/privkey.pem"
  rm -rf "$tmp"
  say "certificate for $d and node-a..d.$d installed in the relay (90 days; rerun relay-tls then relay-up to renew)"
}

relay_up() {
  need_ip
  incus exec relay -- test -f /etc/letsencrypt/live/saga-relay/fullchain.pem || die "run 'vps.sh relay-tls' first"
  local bin image
  image=$(in_h a sh -c "docker image ls --format '{{.Repository}}:{{.Tag}}' | grep '/ngrok:' | head -1")
  [[ -n "$image" ]] || die "no ngrok image in hosp-a yet: deploy (or build) first"
  bin=$(mktemp)
  in_h a docker run --rm --entrypoint cat "$image" /usr/local/bin/ngrokd > "$bin"
  incus file push --mode 0755 "$bin" relay/usr/local/bin/ngrokd.new
  incus exec relay -- mv -f /usr/local/bin/ngrokd.new /usr/local/bin/ngrokd
  rm -f "$bin"
  incus exec relay -- mkdir -p /etc/ngrokd
  push_text relay/etc/ngrokd/ngrokd.env 0644 "RELAY_DOMAIN=$(domain)"
  incus file push --mode 0644 "$VPS/relay/ngrokd.service" relay/etc/systemd/system/ngrokd.service
  incus exec relay -- systemctl daemon-reload
  incus exec relay -- systemctl enable --quiet ngrokd
  say "restarting the relay container"
  incus restart relay --force
  sleep 6
  say "ngrokd: $(incus exec relay -- systemctl is-active ngrokd)"
}

dns() {
  need_ip
  local br
  for br in hospa hospb hospc hospd; do
    incus network set "$br" raw.dnsmasq "address=/saga/$VPS_IP"
  done
}

running_images() {
  local v
  [[ -n "${SAGA_IMAGES_SET:-}" ]] && return
  has_env a || return 0
  v=$(in_h a sh -c "grep '^SAGA_IMAGES=' $APP/deploy/vps/hospital.env | cut -d= -f2-")
  [[ -n "$v" ]] && SAGA_IMAGES=$v
  v=$(in_h a sh -c "grep '^SAGA_TAG=' $APP/deploy/vps/hospital.env | cut -d= -f2-")
  [[ -n "$v" ]] && SAGA_TAG=$v
  return 0
}

write_env() {
  local h=$1 name=${2:?name} city=${3:?city} lat=${4:?lat} lng=${5:?lng} n bootstrap seeds pw
  need_ip
  n=$(num "$h")
  if [[ "$h" == a ]]; then bootstrap=true seeds=""; else bootstrap=false seeds="pd.node-a.saga:17001"; fi
  if has_env "$h"; then say "hosp-$h already has a hospital.env; keeping it"; return; fi
  [[ "$h" == a ]] || running_images
  pw=$(openssl rand -hex 16)
  push_text "hosp-$h$APP/deploy/vps/hospital.env" 0600 \
    "NODE_ID=node-$h" "PROFILE_NAME=$name" "PROFILE_CITY=$city" "PROFILE_LAT=$lat" "PROFILE_LNG=$lng" \
    "RELAY_HOST=$(domain)" "PD_PORT=1700$n" "NATS_PORT=1400$n" "BACKUP_PORT=1900$n" \
    "PD_BOOTSTRAP=$bootstrap" "PD_SEEDS=$seeds" "POSTGRES_PASSWORD=$pw" "SAGA_DEMO=1" "DEV_ENDPOINTS=true" \
    "SAGA_IMAGES=$SAGA_IMAGES" "SAGA_TAG=$SAGA_TAG"
  say "hosp-$h: hospital.env written (node-$h, tunnels 1700$n/1400$n/1900$n, bootstrap=$bootstrap)"
}

csr() {
  local h=$1
  num "$h" >/dev/null
  in_h "$h" test -f "$PKI/node-$h/ca.key" && in_h "$h" test -f "$PKI/node-$h/ca.crt" && die "hosp-$h is already admitted"
  push "$h"
  in_h "$h" bash "$APP/deploy/pki/pki.sh" node-csr "node-$h" --node-dir "$PKI"
  incus file pull "hosp-$h$PKI/node-$h/ca.csr" "$HOME/node-$h.csr"
}

install_bundle() {
  local h=$1 bundle=${2:?bundle}
  num "$h" >/dev/null
  [[ -f "$bundle" ]] || die "$bundle: no such file"
  in_h "$h" sh -c "find $PKI -type d \\( -name '*.crt' -o -name '*.key' -o -name '*.pub' \\) -prune -exec rm -rf {} +" 2>/dev/null || true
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
    in_h "$h" test -f "$PKI/$f" || die "hosp-$h has no $f yet: admit it first (deploy/vps/admit.sh on the laptop)"
  done
}

up() {
  certs_ready "$1"
  compose "$1" up -d --quiet-pull
  compose "$1" up -d --force-recreate --no-deps uplink
}

secret() {
  local key=${1:?usage: vps.sh secret NAME (value on stdin)} value h
  [[ "$key" =~ ^[A-Z_][A-Z0-9_]*$ ]] || die "secret name must be an upper-case variable name"
  IFS= read -r value || true
  [[ -n "$value" ]] || die "no value on stdin"
  [[ "$value" != *"'"* && "$value" != *"|"* ]] || die "the value may not contain ' or |"
  for h in a b c d; do
    exists "hosp-$h" && has_env "$h" || continue
    set_env "$h" "$key" "$value"
    say "hosp-$h: $key set (restart with 'vps.sh up $h' or the next deploy)"
  done
}

admin_door() {
  proxy hosp-a admin 127.0.0.1:7441 127.0.0.1:7443
  echo "on the laptop: ssh -N -L 7441:127.0.0.1:7441 saga@$VPS_IP, then https://127.0.0.1:7441 with the admin cert"
}

status() {
  local h n
  for h in a b c d; do
    exists "hosp-$h" || continue
    # No -f: a degraded node answers 503 with the reason in the body.
    n=$(in_h "$h" sh -c 'curl -sS -m 3 http://127.0.0.1:8080/healthz 2>/dev/null' || true)
    if [[ -z "$n" ]]; then echo "hosp-$h: node not answering"; continue; fi
    echo "hosp-$h: $(echo "$n" | jq -c '{status, db, cluster: .cluster.source, peers: (.nats.peers | map_values(.nats)), outbox}' 2>/dev/null || echo "$n")"
  done
  echo "disk: $(df -h / | awk 'NR == 2 {print $5 " used, " $4 " free"}')"
  incus exec relay -- systemctl is-active ngrokd >/dev/null 2>&1 && echo "relay: ngrokd active" || echo "relay: ngrokd NOT active"
}

cmd=${1:-}
shift || true
case "$cmd" in
  bootstrap) bootstrap ;;
  add-hospital) add_hospital "${1:-}" ;;
  deploy) deploy "${1:-}" ;;
  relay-tls) relay_tls ;;
  relay-up) relay_up ;;
  dns) dns ;;
  build) build ;;
  ship) ship "${1:-}" ;;
  push) push "${1:-}" ;;
  env) write_env "${1:-}" "${2:-}" "${3:-}" "${4:-}" "${5:-}" ;;
  csr) csr "${1:-}" ;;
  install) install_bundle "${1:-}" "${2:-}" ;;
  up) up "${1:-}" ;;
  down) compose "${1:-}" down ;;
  secret) secret "${1:-}" ;;
  admin-door) admin_door ;;
  status) status ;;
  *) usage; exit 1 ;;
esac
