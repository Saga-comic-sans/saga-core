#!/bin/sh
set -eu

: "${NODE_ID:?NODE_ID is required}"
PEERS="${PEERS:-}"
CONF=/tmp/nats.conf

stream() { echo "OUT_$(echo "$1" | tr 'a-z-' 'A-Z_')"; }

SELF_STREAM=$(stream "$NODE_ID")

{
  cat <<EOF
server_name: $NODE_ID
listen: 0.0.0.0:4222
http: 0.0.0.0:8222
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
} > "$CONF"

exec nats-server --config "$CONF" "$@"
