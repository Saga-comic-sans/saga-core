# ADR-006: NATS peer permissions follow PD through a config rewrite and reload

- **Status:** accepted
- **Date:** 2026-12-11
- **Deciders:** project owner

## Context

Each node runs a standalone NATS server. Peers connect to it with their `grpc`
certificate (`verify_and_map: true`, user = DNS SAN `grpc.<peer>.saga`) and may
only read their own `to-<peer>` consumer on the node's `OUT_<NODE>` stream
([nats-architecture.md](../nats-architecture.md#6-security-and-network)).

Until issue #30 the peer users were generated from a static `PEERS` variable
when the NATS container started, so a new, revoked or removed member needed a
restart. With membership in PD, a node must grant and withdraw peer access by
itself, without a restart and without anyone editing files.

Two mechanisms were possible (NATS 2.15.3 in compose):

- **(a) Config rewrite and reload:** the node backend renders the peer users
  from its PD snapshot and NATS reloads its configuration.
- **(b) Auth callout:** NATS sends every connection to a service in the node
  backend, which answers with a signed user JWT holding the permissions.

## Decision

Use **(a)**.

- The node backend's reconciler renders the whole `authorization` block (the
  node's own user plus one user per approved member, permissions exactly as in
  nats-architecture.md) with `natsio.RenderUsers` and writes it atomically to
  `users.conf` in a volume shared with the NATS container
  (`NATS_USERS_FILE=/nats-users/users.conf`). It writes only when the content
  changes.
- `deploy/nats/entrypoint.sh` includes `users.conf` from the main config. A
  small loop in the NATS container checks the file every 2 s; on a change it
  validates the configuration (`nats-server -t`) and sends `SIGHUP` to
  `nats-server`. An invalid file is logged and the running configuration is
  kept.
- On reload NATS re-checks connected clients: a client whose user was removed
  is disconnected ("authorization violation"), so a revoked or removed peer
  loses access at once. Down members keep their user.
- Before the backend has written a file, the entrypoint writes one with only
  the node's own user, so the local backend can always connect.
- `PEERS` (with `PEERS_STATIC=true` on the backend) is still accepted by the
  entrypoint for tests and dev setups without PD; it then writes the static
  users and does not watch the file.

## Alternatives considered

- **(b) Auth callout** (NATS 2.10+). It needs a new direct dependency
  (`github.com/nats-io/jwt/v2`, with `nkeys`) to issue user JWTs, an issuer
  account key to manage, and `auth_users` exemptions. Above all it puts the
  node backend on the connection path of its own NATS server: while the
  backend is down or restarting, every peer connection waits for the callout
  timeout (2 s) and is then refused, so peers cannot pull the node's pending
  events even though NATS itself is up. That couples two processes the design
  keeps independent ([domain-rules](../../guides/general/domain-rules.md):
  local-first, nothing blocks on another component). The current NATS docs also
  do not state that the callout request carries the verified client chain,
  which the mapping from certificate to node relies on.

## Consequences

- No new dependency; NATS keeps serving peers with the last rendered users
  while the backend is down.
- Access changes take effect within about 2 s of the reconciler writing the
  file (one reconcile, at most 15 s after the PD change on the periodic tick,
  usually immediately on the watch).
- The backend and NATS containers share one small volume, and the NATS
  container runs a polling loop next to `nats-server`.
- NATS itself does not check PD's revocation list during the TLS handshake; a
  revoked peer is refused because its user is gone, not because of its
  certificate. The node backend's own client connections check the list
  (`mtls.WithRevocation` backed by the cached snapshot).
