# Service discovery

This document describes how saga nodes find each other through PD. Identities
are in [pki-and-mtls.md](pki-and-mtls.md), joining and removal in
[node-lifecycle.md](node-lifecycle.md), and network layers in
[networking.md](networking.md).

> **Status: Planned.** PD today is a stub that serves `GET /healthz` and checks
> that its data directory is writable. Raft, member records, leases, watches
> and the revocation list are not built.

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
