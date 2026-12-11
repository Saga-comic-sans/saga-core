# Service discovery

This document describes how saga nodes find each other through PD. Identities
are in [pki-and-mtls.md](pki-and-mtls.md), joining and removal in
[node-lifecycle.md](node-lifecycle.md), and network layers in
[networking.md](networking.md).

> **Status.** Implemented: the Raft core with a **static** 3-voter cluster
> (node-a, node-b, node-c), durable WAL and snapshots, the mTLS gRPC transport,
> a versioned FSM (members and a config store) and the admin API; see
> [PD internals](#pd-internals). **Planned:** member records with addresses and
> status beyond the static list, leases, watches, the revocation list and
> dynamic membership (PD-2 #29, PD-3 #30).

## Purpose

PD tells each node:

- which other nodes exist;
- how to reach their gRPC, NATS and PD endpoints;
- whether they are alive;
- whether they are revoked.

PD is never on the data path. Events go over NATS and reads go over gRPC,
directly between nodes. PD only tells a node where those peers are and whether
they may be trusted.

## PD (Planned)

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

`cmd/pd` with `internal/pd/{raftnode,transport,fsm,api}`, on `go.etcd.io/raft/v3`
and etcd's `wal` and `snap` packages, following `contrib/raftexample`.

### Storage

| Path | Holds |
|---|---|
| `PD_DATA_DIR/raft-id` | The Raft id, derived from the node id (FNV-64a) on first start and checked on every restart; a data dir from another node is refused |
| `PD_DATA_DIR/wal/` | etcd WAL: HardState and entries, fsynced before anything is sent |
| `PD_DATA_DIR/snap/` | etcd snapshots: the whole FSM state at an applied index; the last 3 are kept |

On start PD loads the newest snapshot the WAL knows, replays the WAL, restores
HardState and entries into `raft.MemoryStorage` and the FSM from the snapshot.
A first start (no WAL) starts the static cluster from `PD_INITIAL_PEERS`; later
starts restart from the saved state.

### Ready loop

One goroutine (`raftnode.Node.Run`) handles each `Ready` in this order:

1. persist the snapshot (if any), then HardState and entries to the WAL, fsynced:
   **persist before send**, so no peer ever sees a vote or entry this node
   could forget after a crash;
2. apply an incoming snapshot to storage and the FSM;
3. append the entries to `MemoryStorage`;
4. send the messages;
5. apply committed entries: normal entries to the FSM (waking the proposer),
   configuration changes to Raft and the members map;
6. `Advance`.

### Transport

- gRPC `RaftService.Stream`, one bidirectional stream per peer, mTLS with the
  `pd` certificates (`pd.<node>.saga`). A stream is accepted only from a `pd`
  certificate of a member, and every message's sender must be the Raft id
  derived from that certificate.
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
- State: the members (from the configuration-change entries of the static
  cluster) and a `config` key/value store (`SetConfig`).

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
| gRPC `PDService` (`PD_ADDR`, `:7000`; certificates `pd` or `grpc`) | `SetConfig`, `GetConfig(consistency)`, `Status`, `Members`, `Ping` |
| HTTP (`HTTP_ADDR`, `:7080`) | `GET /healthz`, `GET /status` (id, role, leader, term, commit/applied/snapshot index, per-peer reachability and stream counters), `GET /members` |

## Member record

PD stores one record per node. Example:

```json
{
  "node_id": "node-4",
  "grpc_addr": "grpc.node-4.saga:<port>",
  "nats_addr": "nats.node-4.saga:<port>",
  "pd_addr": "pd.node-4.saga:<port>",
  "ca_fingerprint": "sha256:<fingerprint of node-4's intermediate certificate>",
  "status": "approved",
  "lease_expires_at": "2026-12-11T10:15:30Z"
}
```

| Field | Meaning |
|---|---|
| `node_id` | Node identifier, must match the name in its certificate |
| `grpc_addr`, `nats_addr`, `pd_addr` | Addresses peers dial for each service |
| `ca_fingerprint` | Fingerprint of the node's intermediate CA certificate |
| `status` | `approved` or `revoked` |
| `lease_expires_at` | When the node's liveness lease expires |

Host names in the example are illustrative; ports are not decided.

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

- Each node's backend reads the member list from its **local** PD and watches
  it for changes.
- **New approved member:** create a durable NATS consumer on the new member's
  `OUT_` stream, and allow the new member to consume the local `OUT_` stream.
  The stream and consumer layout is in
  [nats-architecture.md](nats-architecture.md).
- **Down:** mark the member unreachable for gRPC reads. Keep its consumers.
- **Revoked:** delete its consumers and permissions and refuse its connections.
- The member list is cached on local disk.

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

1. **`PEERS` before PD.** [nats-architecture.md](nats-architecture.md) uses a
   static `PEERS` environment variable until PD exists. It is not in the repo
   yet, and it is not decided whether it is removed once PD exists or kept as
   a fallback.
2. **Backup locations.** [architecture.md](architecture.md) lists backup
   locations as PD metadata. They are not part of the member record above.
3. **PD transport.** PD's `/healthz` is plain HTTP inside the dev network and
   its port is published on the host. The design puts PD traffic under mTLS.
4. **Applying NATS permissions.** Allowing a new member to consume the local
   `OUT_` stream requires changing NATS users at runtime. How this is reloaded
   automatically is open (also listed in
   [nats-architecture.md](nats-architecture.md)).
