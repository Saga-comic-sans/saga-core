#!/bin/sh
set -eu

: "${NODE_ID:?NODE_ID is required}"
PEERS="${PEERS:-}"
USERS_DIR="${USERS_DIR:-/nats-users}"
PID=/tmp/nats.pid

stream() { echo "OUT_$(echo "$1" | tr 'a-z-' 'A-Z_')"; }

SELF_STREAM=$(stream "$NODE_ID")

static_users() {
  cat <<EOF
authorization {
  users = [
    { user: "grpc.$NODE_ID.saga" }
EOF
  for entry in $(echo "$PEERS" | tr ',' ' '); do
    peer=${entry%%=*}
    case "$peer" in
      node-*) ;;
      *) echo "nats entrypoint: invalid peer entry '$entry'" >&2; exit 1 ;;
    esac
    cat <<EOF
    {
      user: "grpc.$peer.saga"
      permissions: {
        publish: {
          allow: [
            "\$JS.API.CONSUMER.INFO.$SELF_STREAM.to-$peer",
            "\$JS.API.CONSUMER.MSG.NEXT.$SELF_STREAM.to-$peer",
            "\$JS.ACK.$SELF_STREAM.to-$peer.>"
          ]
        }
        subscribe: { allow: ["_INBOX.>"] }
      }
    }
EOF
  done
  cat <<EOF
  ]
}
EOF
}

mkdir -p "$USERS_DIR"
USERS="$USERS_DIR/users.conf"
if [ -n "$PEERS" ]; then
  static_users > "$USERS"
elif [ ! -s "$USERS" ]; then
  PEERS="" static_users > "$USERS"
fi
chown 65532:65532 "$USERS_DIR" "$USERS"
chmod 0755 "$USERS_DIR"
CONF="$USERS_DIR/nats.conf"

cat > "$CONF" <<EOF
server_name: $NODE_ID
listen: 0.0.0.0:4222
http: 0.0.0.0:8222
pid_file: "$PID"
ping_interval: "5s"
ping_max: 3

jetstream {
  store_dir: /data
  domain: $NODE_ID
}

tls {
  cert_file: "/certs/nats.chain.crt"
  key_file: "/certs/nats.key"
  ca_file: "/certs/root.crt"
  min_version: "1.3"
  verify_and_map: true
  timeout: 2
}

include "users.conf"
EOF

if [ -z "$PEERS" ]; then
  (
    last=$(cksum "$USERS")
    while sleep 2; do
      [ -f "$PID" ] || continue
      now=$(cksum "$USERS" 2>/dev/null || echo missing)
      [ "$now" = "$last" ] && continue
      if nats-server -c "$CONF" -t >/dev/null 2>&1; then
        kill -HUP "$(cat "$PID")" && echo "nats entrypoint: peer users changed, reloaded"
        last=$now
      else
        echo "nats entrypoint: new peer users file is invalid, keeping the running config" >&2
        last=$now
      fi
    done
  ) &
fi

exec nats-server --config "$CONF" "$@"
