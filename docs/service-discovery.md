# Service discovery

This document describes how saga nodes find each other through PD. Identities
are in [pki-and-mtls.md](pki-and-mtls.md), joining and removal in
[node-lifecycle.md](node-lifecycle.md), and network layers in
[networking.md](networking.md).

> **Status.** Implemented: the Raft core (#33) with durable WAL and snapshots,
> the mTLS gRPC transport and a versioned FSM; dynamic membership (#29):
> bootstrap, join through seeds, learners and voters, member records with
> addresses, profiles and leases, the revocation list and the admin endpoints;
> see [PD internals](#pd-internals) and [node-lifecycle.md](node-lifecycle.md).
> **Planned:** watches and nodes reading PD (PD-3 #30).

## Purpose

PD tells each node:

- which other nodes exist;
- how to reach their gRPC, NATS and PD endpoints;
- whether they are alive;
- whether they are revoked.

PD is never on the data path. Events go over NATS and reads go over gRPC,
directly between nodes. PD only tells a node where those peers are and whether
they may be trusted.

## PD

- One PD per node, as a separate process or container.
- PD instances form a Raft cluster using `go.etcd.io/raft/v3`, with PreVote and
  CheckQuorum enabled and election timeouts tuned for WAN latency.
- The Raft WAL and snapshots are stored on a persistent volume.
- 3–5 nodes are **voters**. All other nodes are **learners**: they receive the
  replicated log but do not vote.
- The leader is elected and can move between voters. No node is permanently in
  charge.

```mermaid
flowchart LR
    subgraph VOTERS["voters (3)"]
        P1["pd on node-1"]
        P2["pd on node-2"]
        P3["pd on node-3"]
    end
    P4["pd on node-4<br/>learner"]
    P5["pd on node-5<br/>learner"]

    P1 <-->|Raft, mTLS| P2
    P2 <-->|Raft, mTLS| P3
    P1 <-->|Raft, mTLS| P3
    VOTERS -->|log replication| P4
    VOTERS -->|log replication| P5
```

**Why not 2 voters.** Raft needs a majority (quorum) to commit a change. With
1 voter the quorum is 1, and only that voter's failure blocks writes. With 2
voters the quorum is 2, so the failure of **either** voter blocks writes. Two
voters therefore fail twice as often as one, without tolerating any failure. 3
voters tolerate 1 failure; 5 voters tolerate 2.

## PD internals

`cmd/pd` with `internal/pd/{server,raftnode,transport,fsm,api}`, on `go.etcd.io/raft/v3`
and etcd's `wal` and `snap` packages, following `contrib/raftexample`.

### Storage

| Path | Holds |
|---|---|
| `PD_DATA_DIR/raft-id` | The Raft id, derived from the node id (FNV-64a) on first start and checked on every restart; a data dir from another node is refused |
| `PD_DATA_DIR/wal/` | etcd WAL: HardState and entries, fsynced before anything is sent |
| `PD_DATA_DIR/snap/` | etcd snapshots: the whole FSM state at an applied index; the last 3 are kept |
| `PD_DATA_DIR/peers.json` | Last known peer addresses, used by the transport after a restart until the log is replayed |

On start PD loads the newest snapshot the WAL knows, replays the WAL, restores
HardState and entries into `raft.MemoryStorage` and the FSM from the snapshot.
A first start (no WAL) either bootstraps a one-voter cluster or joins through
seeds ([startup decision](node-lifecycle.md#startup-decision)); later starts
restart from the saved state.

### Ready loop

One goroutine (`raftnode.Node.Run`) handles each `Ready` in this order:

1. persist the snapshot (if any), then HardState and entries to the WAL, fsynced:
   **persist before send**, so no peer ever sees a vote or entry this node
   could forget after a crash;
2. apply an incoming snapshot to storage and the FSM;
3. append the entries to `MemoryStorage`;
4. send the messages;
5. apply committed entries: normal entries to the FSM (waking the proposer),
   configuration changes (`ConfChange` and `ConfChangeV2`) to Raft and the
   member records, then update the transport's peers;
6. `Advance`.

### Transport

- gRPC `RaftService.Stream`, one bidirectional stream per peer, mTLS with the
  `pd` certificates (`pd.<node>.saga`). A stream is accepted only from a `pd`
  certificate that is not revoked or removed, and every message's sender must
  be the Raft id derived from that certificate.
- Peers are dynamic: the set of outgoing links follows the approved members
  after every configuration change or snapshot.
- One bounded outgoing queue per peer. A full queue, or a peer whose stream is
  down, drops the message and reports the peer unreachable; Raft retransmits.
- The receiver acknowledges delivery about every 250 ms; a stream whose
  messages go unacknowledged for 5 s is closed and redialled, so a half-dead
  connection never looks healthy. Reconnects back off up to 1 s.
- Snapshots are sent in 256 KiB chunks; the receiver reports back and PD calls
  `ReportSnapshot`.

### FSM

- Commands are a versioned envelope (`type`, `version`, `request_id`,
  `payload`). Unknown types or versions are rejected before they are proposed,
  so old logs stay readable as commands are added.
- Apply is deterministic: no clock, no randomness; the snapshot is JSON with
  sorted keys.
- State: the member records (written by configuration changes, whose context
  carries the record), the revocation list (intermediate fingerprint → node),
  ownership transfers and a `config` key/value store.
- Commands: `set_config`, `renew_lease`, `update_profile`, `revoke`,
  `decommission` (all version 1).
- Membership changes are Raft `ConfChangeV2` proposals. A change Raft ignores
  (another one is still pending, e.g. leaving a joint configuration) is
  proposed again with the same request id until it is applied.

### Consistency

| Call | How |
|---|---|
| `SetConfig` | `Propose`: wait until applied locally, return the index. A follower's proposal reaches the leader through Raft's proposal forwarding, over the same mTLS stream. No quorum → `Unavailable` after 5 s |
| `GetConfig` / `Members`, linearizable (default) | `ReadIndex` (Raft forwards it to the leader), wait until applied ≥ that index, then read. No quorum → `Unavailable` |
| `GetConfig` / `Members`, local | Read the local applied state; may be stale, returns the applied index |

### Snapshots and timing

| Setting | Default | Why |
|---|---|---|
| `PD_SNAPSHOT_COUNT` | 10 000 applied entries | Bounded WAL and restart time; 5 000 entries kept after compaction so a slow follower can catch up from the log |
| `PD_TICK` | 100 ms | One Raft tick |
| `PD_HEARTBEAT_TICK` | 3 (300 ms) | Several heartbeats fit in a WAN round trip budget |
| `PD_ELECTION_TICK` | 30 (3 s) | 10× the heartbeat: WAN latency spikes do not trigger elections |

PreVote and CheckQuorum are on: a partitioned node cannot disrupt the cluster
when it returns, and a leader without a majority steps down.

### API

| Interface | Endpoints |
|---|---|
| gRPC `PDService` (`PD_ADDR`, `:7000`; certificates `pd` or `grpc`) | `SetConfig`, `GetConfig(consistency)`, `Status`, `Members`, `Ping`, `Join` (`pd` certificate), `UpdateProfile` (own node only) |
| HTTP (`HTTP_ADDR`, `:7080`) | `GET /healthz`, `GET /status` (id, role, leader, term, commit/applied/snapshot index, voters, learners, per-peer reachability and stream counters), `GET /members` (records with `down`, transfers) |
| HTTPS admin (`PD_ADMIN_ADDR`, `:7443`; admin certificate) | `POST /members/{id}/promote`, `/demote`, `/revoke`, `/decommission` ([node-lifecycle.md](node-lifecycle.md#admin-endpoints)) |

### Configuration

| Variable | Default | Meaning |
|---|---|---|
| `PD_BOOTSTRAP` | `false` | Create a new cluster on a first start |
| `PD_SEEDS` | | Seeds, `pd.<node>.saga:<port>` or `<node>=<host:port>`, comma separated; wins over the file |
| `PD_SEEDS_FILE` | | `seeds.json` from the admission bundle |
| `PD_JOIN_TIMEOUT` | `2m` | Give up joining after this |
| `PD_ADVERTISE_ADDR` | `pd.<node>.saga:<port of PD_ADDR>` | Address other PDs dial |
| `PD_ADMIN_ADDR` | `:7443` | Admin listener |
| `PD_LEASE_INTERVAL`, `PD_LEASE_TTL` | `10s`, `30s` | Lease renewal and expiry |
| `PD_NODE_GRPC_ADDR`, `PD_NODE_NATS_URL`, `PD_BACKUP_ADDR` | | Addresses recorded at join |
| `PD_PROFILE_NAME`, `PD_PROFILE_CITY`, `PD_PROFILE_LAT`, `PD_PROFILE_LNG` | | Profile recorded at join |

## Member record

PD stores one record per node. Example:

```json
{
  "raft_id": 16615784268835639404,
  "node_id": "node-4",
  "addr": "pd.node-4.saga:7000",
  "grpc_addr": "grpc.node-4.saga:9090",
  "nats_url": "tls://nats.node-4.saga:4222",
  "backup_addr": "",
  "profile": {"name": "Hospital 4", "city": "Oran", "lat": 35.69, "lng": -0.63},
  "status": "approved",
  "voter": false,
  "ca_fingerprint": "<sha256 of node-4's intermediate certificate, hex>",
  "lease_expires_unix_ms": 1797012121516,
  "down": false
}
```

| Field | Meaning |
|---|---|
| `node_id`, `raft_id` | Node identifier (must match its certificate) and the Raft id derived from it |
| `addr`, `grpc_addr`, `nats_url`, `backup_addr` | Addresses peers dial for each service |
| `profile` | Name, city and coordinates; changed only by the node itself |
| `status` | `approved`, `revoked` or `removed` |
| `voter` | Voter or learner |
| `ca_fingerprint` | Fingerprint of the node's intermediate CA certificate |
| `lease_expires_unix_ms`, `down` | Lease expiry; `down` is computed when read, never stored |

## Liveness

Liveness uses leases with a TTL. Each node renews its lease periodically
(e.g. every ~10 s, TTL ~30 s).

- If the lease expires, the node is shown as **down**. Its record is kept.
- When the node renews again, it is shown as up, and sync resumes
  automatically: peer consumers were never deleted, so they continue from
  where they stopped.

A node being down is not the same as being revoked. Down is temporary and
changes nothing except gRPC reachability; revoked removes the node.

## How nodes use PD

```mermaid
flowchart TD
    W["node backend watches local PD"] --> E{"member change"}
    E -->|"new approved member"| A["create durable NATS consumer on its OUT_ stream<br/>allow it to consume local OUT_ stream"]
    E -->|"lease expired (down)"| D["mark unreachable for gRPC<br/>keep consumers"]
    E -->|"revoked"| R["delete consumers and permissions<br/>refuse connections"]
    W --> C[("member list cached on local disk")]
```

Implemented in `backend/internal/node/cluster` (#30).

### Watch

`PDService.Watch` streams `MembershipSnapshot`s (`WatchResponse`): every
member record (with `down`), the revoked intermediate fingerprints, the
ownership transfers, the applied index and `has_leader`. The full snapshot is
sent when the stream opens, then again after every committed change and when a
lease runs out. It reads the local applied state, so it works on followers and
learners. Only the backend of the same node may watch (`grpc` certificate with
the PD's own node id).

### Watcher and cache

- The backend loads `CLUSTER_CACHE` (`/var/lib/saga/cluster/members.json`)
  first, so it works at once, then watches its local PD (`PD_ADDR`, default
  `pd.<node>.saga:7000`) over mTLS and reconnects with backoff (0.5 s to 10 s).
- Every snapshot from a PD with a leader replaces the cache (atomic write).
- If PD is unreachable or reports no leader, the backend keeps the cached
  snapshot. `/healthz` shows `cluster.source` (`pd`, `cache`, `static` or
  `none`), `cluster.age_seconds` (time since the snapshot was received),
  `applied_index` and the member count.

### Reconciler

Runs on every snapshot and every `RECONCILE_INTERVAL` (15 s); it only acts on
differences, so running it twice on the same snapshot changes nothing.

| Member | Action |
|---|---|
| New approved | Upsert its `peers` row (profile, addresses, `online`); create `to-<peer>` on the local `OUT_` stream; start a peer consumer connection to its NATS; add its NATS user |
| Down (lease expired) | Row `offline`; consumers, connection and NATS user kept |
| Removed or revoked | Row `removed_at`; delete `to-<peer>`; stop the peer connection; remove its NATS user (NATS reload disconnects it) |
| Missing from the snapshot | Nothing is deleted |

Every change is logged (`reconcile: ...`). A ping or send to a removed member
is refused at emit (unknown target).

### Revocation in node mTLS

The backend's NATS clients (local server and peer connections) use
`mtls.WithRevocation` backed by the cached snapshot: a chain through a revoked
intermediate is refused on its next handshake, and the reconciler closes the
existing peer connection. Peer access to the node's own NATS server follows the
users file ([ADR-006](adr/006-nats-permissions-follow-pd.md)).

### Ownership transfers

A transfer in the snapshot (`decommission`) is applied once per node in one
transaction: `origin_peer_id` of the old owner becomes the new owner (or NULL
when the new owner is this node) on `patients`, `record_versions`,
`resources`, `workflows` and `staff`; the transfer is recorded in
`ownership_transfers` by its PD index and audit-logged. A replayed snapshot
finds the record and changes nothing.

## Backup metadata

PD holds placement metadata for backups, never backup data
([backups.md](backups.md)):

- `backup.*` settings in the config store (`backup.default_rf`,
  `backup.rf.<node>`, `backup.write_quorum`, `backup.keep_base`,
  `backup.down_grace`, `backup.diverse`), changed with the admin endpoint
  `PUT /config/{key}` (admin certificate, `backup.*` keys only, values
  validated);
- one `backup_report` per owner (replicas, latest base backup and time, latest
  safe WAL per replica), written by that owner's `backup` identity through
  `PDService.ReportBackup`, batched, and served at `GET /backups`;
- each member's `backup_addr`, refreshed by the member's own PD after a restart
  (`update_addresses`), so placement can dial it.

The `backup` identity may watch its own node's membership (`Watch`) and read
the config, like the node backend.

## PD without quorum

If PD loses quorum (for example, a network partition leaves fewer than a
majority of voters reachable):

- Nodes keep working and keep syncing with the cached member list.
- Only joins, removals and status changes wait until quorum returns.
- A node that restarts during this time loads the cached list from disk.

## Discovery vs identity

Discovery says where to connect; mTLS proves who answered. PD gives a node an
address. The mTLS handshake ([pki-and-mtls.md](pki-and-mtls.md)) then verifies
the certificate presented at that address. A wrong certificate at a correct
address is rejected, so a wrong or tampered PD entry cannot make a node trust
an impostor.

## Open questions

1. **Unauthenticated status port.** `GET /members` (and `/status`, `/backups`)
   on PD's HTTP port `:7080` needs no certificate: anyone who reaches the port
   reads the member list (addresses, profiles, certificate fingerprints,
   leases). It changes nothing and holds no keys or patient data, but it maps
   the network, and compose publishes it on the host (7081–7083). Callers:
   `saga-restore` (placement), `pki.sh sign-node --seeds-from`, the recovery
   and drill scripts, and the chaos tests; node backends and backup agents use
   the mTLS `Watch` stream instead. Option: move `saga-restore` and `pki.sh` to
   mTLS `PDService.Members` and keep only `/healthz` on plain HTTP, or bind the
   port to localhost.
2. **Stale learners.** Revoked or removed members stay in the Raft
   configuration as learners; nothing removes them yet.
