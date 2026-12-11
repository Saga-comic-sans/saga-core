# ADR-005: No replicas; live requests and targeted sends

- **Status:** accepted
- **Date:** 2026-12-11
- **Deciders:** saga maintainers

## Context

The first schema assumed replicas: every node would keep read-only copies of
other nodes' records, with `home_peer_id` naming the single writer and
`last_synced_at`, `sync_state`, `hlc` and a cross-node `version` to keep them
consistent. Keeping replicas consistent needs version checks between nodes,
conflict handling and reconciliation, and replica rows break local foreign
keys: a copied patient points at another node's staff and departments.

The design in [nats-architecture.md](../nats-architecture.md) moved to two
explicit kinds of exchange between nodes instead. The schema and config still
carried the replica model and three node id formats (`hospital_a` in config,
`node-03` in the database, `node-a` in certificates).

## Decision

- **Nodes never store other nodes' records.** There are no replicas.
- **Live requests:** gRPC over mTLS. The result is shown, not stored. When the
  peer is unreachable, the data is shown as unavailable.
- **Targeted sends:** NATS JetStream, queued until the receiver is online. The
  receiver stores the sent data **as its own**, with `origin_peer_id` = the
  sender (NULL = created here). It may then change it like any of its rows.
- **One node id format everywhere:** `node-a`, `node-b`, `node-c` (`NODE_ID`),
  the same ids the certificates use.
- **`peers` is a local projection of membership:** this node (from `NODE_ID`)
  and the other nodes from the static `PEERS` config now, PD later. Rows are
  never deleted; a node that leaves `PEERS` is marked removed. There is no
  coordinator node.
- **`version`** is a local optimistic-locking counter (`WHERE id = $1 AND
  version = $2`, conflict on 0 rows), never compared across nodes.
- **`inbox`** only deduplicates received NATS messages.
- **Peer display data is temporary demo data.** Each node seeds its own
  profile (name, city, coordinates, capacity) as its own data. The profiles of
  the other nodes in `peers` are filled by the demo seeder and flagged
  `profile_is_demo`. They are replaced later by PD (the static profile: name,
  city, coordinates) and gRPC requests (live capacity: beds, units,
  ventilators).

Implemented by migration `00010_no_replicas_origin_peer.sql`, `NODE_ID` and
`PEERS` in `internal/platform/config`, and `store.SyncPeers` at node startup.

## Alternatives considered

- **Read-only replicas with version checks** (the previous schema): needs
  conflict handling, reconciliation and cross-node FKs; rejected.
- **Replicas without version checks:** stale copies with no way to tell;
  rejected.

## Consequences

- **Foreign keys stay valid.** Every row references local rows only.
- **References to another node's staff or departments in received data are
  stored as text** (names, labels), not as foreign keys.
- Unique keys are split: `mrn` and `code` are unique among local rows
  (`origin_peer_id IS NULL`) and per sender for received rows.
- Reading another node's data needs that node online; the UI must show
  "unavailable" instead of a stale copy.
- The demo peer profiles look real but are seeded; nothing may rely on them
  for decisions until PD and gRPC provide them.
- Received data can be edited locally; changes are not sent back unless a new
  send is made.

## When to revisit

- If a use case needs another node's data while that node is offline
  (e.g. emergency access to a patient's history): consider an explicit,
  time-limited copy made by a send, not a replica.
- When PD lands: replace the demo profiles and `PEERS`.
