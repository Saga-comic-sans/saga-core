# NATS architecture: a direct mesh between hospitals

## Design principle

**saga has no central node.** No hospital, central server or shared service
sits on the data path between two other hospitals. Every hospital is
independent, and pairs of hospitals exchange events directly. PD exists only
for discovery (which hospitals exist and where to reach them); it never
carries data.

This document explains how that principle shapes event exchange, how the
system behaves under failures, what it costs, and which alternatives we
considered. For the overall system, see [architecture.md](architecture.md).

> **Status: Planned.** Streams, the relay, peer consumers, the inbox and PD
> discovery are not built yet. See [Open questions](#open-questions) for the
> parts of the repo that do not match this design yet.

## 1. The problem

Hospitals must exchange events such as "patient created" or "patient updated":

- **Any hospital can lose its WAN link**, to one peer or to all of them, for
  minutes or for days.
- **No event may be lost**, and applying an event twice must never produce a
  double effect.
- **A hospital must never block on the network.** Local care continues with
  local data.

Inter-hospital sync is therefore asynchronous and eventually consistent. Events
must be buffered at the source while a peer is unreachable, delivered when the
link returns, and the system must know exactly where each receiver stopped.

## 2. Topology

- **One standalone NATS server with JetStream per hospital**, in its own
  JetStream domain (`hospital_a`, `hospital_b`, ...). No leaf nodes, no NATS
  cluster.
- **Full mesh.** Hospitals connect directly to each other's NATS servers over
  mTLS. Every pair of hospitals has its own link.

```mermaid
flowchart LR
    subgraph A["hospital a"]
        direction TB
        NA["node-a"] --> PGA[("postgres-a")]
        NA --> SA["nats-a<br/>domain hospital_a"]
        NA -.-> PDA["pd-a"]
    end
    subgraph B["hospital b"]
        direction TB
        NB["node-b"] --> PGB[("postgres-b")]
        NB --> SB["nats-b<br/>domain hospital_b"]
        NB -.-> PDB["pd-b"]
    end
    subgraph C["hospital c"]
        direction TB
        NC["node-c"] --> PGC[("postgres-c")]
        NC --> SC["nats-c<br/>domain hospital_c"]
        NC -.-> PDC["pd-c"]
    end

    A <== "mTLS link a-b" ==> B
    A <== "mTLS link a-c" ==> C
    B <== "mTLS link b-c" ==> C
```

Each pair link carries both directions: a's node reads b's stream and b's node
reads a's. The same links carry gRPC reads between nodes and Raft traffic
between PDs.

## 3. Event flow (Planned)

1. **Write.** An API handler writes the business data and an `outbox` row in
   **one Postgres transaction**. Handlers never talk to NATS.
2. **Relay.** A relay goroutine in the node, woken by Postgres `LISTEN/NOTIFY`
   plus a 30 s safety tick, publishes outbox rows to the hospital's **own**
   NATS server, into stream `OUT_<HOSPITAL>` on `saga.<hospital_id>.>` (file
   storage, MaxAge 30 days), with `Nats-Msg-Id = event_id`. It then marks the
   rows published. The publish is local, so it works offline.
3. **Peer consumers.** Each node runs a peer-consumer manager. For every peer,
   it connects to the peer's NATS server as a client and reads `OUT_<PEER>`
   through a **durable pull consumer named `to-<self_id>`**. The position is
   stored **on the peer's server**, so after any outage the receiver resumes
   exactly where it stopped.
4. **Apply.** Each event is applied in one transaction together with an
   `inbox` row (unique `event_id`). A replica is overwritten only if the
   incoming version is newer. The consumer **acks only after commit**.

```mermaid
sequenceDiagram
    autonumber
    participant API as node-a API
    participant PGA as postgres-a
    participant R as node-a relay
    participant SA as nats-a, OUT_HOSPITAL_A
    participant CB as node-b peer consumer
    participant PGB as postgres-b

    API->>PGA: BEGIN, write patient + outbox row, COMMIT
    PGA-->>R: NOTIFY (or 30 s tick)
    R->>SA: publish saga.hospital_a.patient.created, Nats-Msg-Id = event_id
    SA-->>R: stored
    R->>PGA: mark outbox row published
    CB->>SA: fetch on durable consumer to-hospital_b
    SA-->>CB: next events after last acked position
    CB->>PGB: BEGIN, insert inbox(event_id), upsert replica if version is newer, COMMIT
    CB->>SA: ack
    Note over CB,SA: if the a-b link is down, fetch fails and is retried, events wait in OUT_HOSPITAL_A
```

## 4. Discovery via PD (Planned)

- **PD runs in every hospital.** The PDs form a Raft cluster. Its leader is
  elected and can move, so no hospital is permanently in charge.
- **Metadata only.** For each hospital PD stores: hospital id, NATS URL, gRPC
  URL, certificate fingerprint and liveness lease.
- **Automatic membership.** Each node watches PD and caches the peer list on
  disk. When the list changes, the node creates or removes durable consumers
  and peer permissions automatically. A new hospital joins with no config
  changes or restarts elsewhere.
- **PD without quorum.** Nodes keep syncing with their cached peers; only
  membership changes wait.
- **Until PD exists**, a static `PEERS` environment variable (id, NATS URL,
  gRPC URL per peer) stands in for it.

## 5. Security and network

- **mTLS on every link.** Each peer authenticates with its client certificate.
  With `verify_and_map`, the certificate is mapped to a NATS user that may only
  use its own `to-<peer_id>` consumer on the local `OUT_` stream and receive
  its deliveries. Peers can never publish to `saga.>` on another hospital's
  server, so no hospital can inject events into another's stream.
- **Inbound connectivity.** Each hospital must accept inbound connections from
  its peers on its NATS and gRPC ports. Recommended: a **WireGuard mesh**
  between hospitals, peer to peer, with no central VPN server. These ports are
  never exposed publicly.

## 6. Failure scenarios

**One hospital offline.** It keeps working locally, and its new events wait in
its `OUT_` stream. When it returns, its peers resume reading from their durable
positions on its server, and it resumes reading theirs.

**One pair link cut (a–b), others fine.** a and b keep syncing with c. Events
between a and b wait in their `OUT_` streams, and a↔b catches up when the link
returns.

**Partial partition (a reaches b, not c).** a's events reach c only when the
a–c link returns. There is no forwarding through b yet. Forwarding is Planned,
and the inbox already makes forwarded duplicates safe.

**PD without quorum.** Data sync continues with the cached peer list. Only
membership changes wait for quorum.

**Relay crash after publish, before marking published.** The row is published
again. Within the duplicate window, `Nats-Msg-Id` deduplication drops the copy
in the stream. Beyond it, the receiver's inbox drops the duplicate.

**Consumer crash before ack.** The sender's server redelivers the event. If the
first attempt committed, the inbox makes the retry a no-op.

**Out-of-order redelivery.** An older event can arrive after a newer one. The
version check prevents older data from overwriting newer data.

**Outage longer than the 30-day retention.** Events older than MaxAge are lost
from the stream before the peer reads them. Recovery needs the Planned
reconciliation job.

## 7. Trade-offs

- **Quadratic growth.** Links grow as N×(N−1)/2 and durable consumers as
  N×(N−1): 10 hospitals means 45 links and 90 consumers.
- **Inbound connectivity is required** between hospitals.
- **No forwarding in partial partitions** (yet).
- **Eventual consistency.** Data from other hospitals can be stale; the UI
  shows `last_synced_at` on replicas.
- **Monitoring is per pair** (Planned): link status, per-peer consumer lag on
  each sender, `OUT_` stream size, and the age of the oldest unpublished outbox
  row.

## 8. Alternatives considered

| Option | Central point on data path | Offline publish | Connections for N hospitals | Inbound ports | Verdict |
|---|---|---|---|---|---|
| **Direct mesh** | No | Yes, to own server | N×(N−1)/2 | Yes | **Chosen** |
| Hub cluster + leaf per hospital | Yes, the hub | Yes, to own leaf | N | No | Suggested alternative |
| Relay publishes to a central server | Yes | No, outbox buffers | N | No | Rejected |
| Kafka | Yes, or a cluster per hospital | No, unless a cluster per hospital | — | Depends | Rejected |
| Postgres logical replication / CDC | No | WAL retained in slots | Per pair | Yes | Rejected |
| Raft/Paxos across hospitals for data | No, but needs a majority | No, in a minority | — | Yes | Rejected |

**Hub cluster + one leaf per hospital (suggested alternative, not rejected).**
Each hospital runs a NATS leaf node that connects outbound only to a shared
3-node hub cluster. Events are stored and forwarded through the hub, firewall
rules are simpler because hospitals accept no inbound connections, and
connections grow linearly. It is not the default because the hub is a central
point on the data path, which violates the design principle. Worth revisiting
if the network grows well beyond about 5–6 hospitals, or if hospital IT cannot
allow inbound connections.

**Relay publishing directly to a central server.** Same centralization problem
as the hub, and the retry logic would live in our code instead of in NATS.

**Kafka.** A central Kafka cluster cannot accept publishes from an offline
hospital. A Kafka cluster per hospital plus MirrorMaker 2 fixes that but is too
heavy for a hospital server room.

**Postgres logical replication / CDC between hospitals.** Replication slots
retain WAL during long outages and can fill the disk. It also couples
hospitals at the database level instead of through explicit event contracts.

**Raft/Paxos across hospitals for data.** A partitioned hospital would be in
the minority and unable to write, which violates the offline requirement. In
CAP terms saga is AP between hospitals and CP inside a hospital.

## Open questions

1. **Dev stack still implements the suggested alternative.** `deploy/nats/`
   contains a central-server config and a leaf config, the compose file runs a
   shared central NATS service on a single shared WAN network, and the Makefile
   has targets to stop and start that service. Standalone per-hospital
   servers, per-pair networks and `PEERS` are not in the repo yet.
2. **Other docs describe the previous design.** `docs/architecture.md` and
   `README.md` still present the leaf-plus-central-server topology as current.
3. **Automatic peer permissions.** The design says nodes add peer permissions
   automatically when PD's list changes. NATS users defined in a server config
   file only change on a config reload. How permissions are updated without
   manual changes is not decided.
4. **PD metadata.** `docs/architecture.md` also lists backup locations in PD;
   this design lists hospital id, NATS URL, gRPC URL, certificate fingerprint
   and liveness lease only.
5. **Consumer naming.** With `HOSPITAL_ID=hospital_a` as in the compose file,
   consumers are named `to-hospital_a`.
