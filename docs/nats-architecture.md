# NATS architecture: targeted sends between nodes

## Design principle

**saga has no central node.** No node, central server or shared service sits on
the data path between two other nodes. There is no hub, no leaf node and no
NATS cluster. Every node is independent, and pairs of nodes talk directly. PD
exists only for discovery (which nodes exist and where to reach them); it never
carries data.

**Nodes never store other nodes' records.** There are no replicas, no version
checks between nodes and no `last_synced_at`. When data crosses nodes it is
either shown and discarded (a request) or handed over and stored by the
receiver as its own data (a send).

This document describes sends over NATS JetStream: topology, flow, security,
failures, trade-offs and alternatives. For the overall system, see
[architecture.md](architecture.md).

> **Status.** Implemented: the event envelope, the outbox write helper, the
> relay core (publishing through an interface), the inbox helper and static
> `PEERS` ([events.md](events.md)). **Planned:** the NATS publisher, streams,
> peer consumers and PD. See [Open questions](#open-questions) for the parts of
> the repo that do not match this design yet.

## 1. Requests vs sends

| | Request (live read) | Send (targeted, queued) |
|---|---|---|
| Transport | gRPC over mTLS, directly to the peer | NATS JetStream, through the sender's own NATS server |
| When the peer is down | Fails; the caller reports the data as **unavailable** | Waits in the sender's stream until the receiver is back |
| Result | Shown to the user, **not stored** | Stored by the receiver **as its own data**, with `origin_peer_id` = sender |
| Example | Viewing a patient's record held by node-b | node-a sends a transfer to node-b |

A node never caches the result of a request as a copy of another node's record.
After a send, the receiver owns what it stored; later changes on the sender are
not propagated unless the sender makes another send.

## 2. Node IDs

Node IDs are `node-a`, `node-b`, `node-c` everywhere, set by the `NODE_ID`
config. The same ID is used in subjects, stream names, consumer names, the
JetStream domain and certificates.

- **JetStream domain:** the node ID itself (`node-a`). NATS 2.15.3 accepts `-`
  in domain names; only `.`, `*` and `>` are rejected (checked with
  `nats:2.15.3-alpine`).
- **Stream name:** `OUT_<NODE>`, the node ID in upper case with `-` replaced
  by `_`: `node-a` → `OUT_NODE_A`. Stream names may not contain `.`; the
  mapping keeps them uniform.
- **Subjects and consumers** use the node ID unchanged: `saga.node-a.…`,
  `to-node-b`.

## 3. Topology

- **One standalone NATS server with JetStream per node**, in its own JetStream
  domain. No leaf nodes, no cluster.
- **Direct links between every pair of nodes**, mTLS on all of them. Each pair
  link carries both directions and also gRPC requests and PD Raft traffic.

```mermaid
flowchart LR
    subgraph A["node-a"]
        direction TB
        NA["backend node-a"] --> PGA[("postgres")]
        NA --> SA["nats<br/>domain node-a<br/>stream OUT_NODE_A"]
        NA -.-> PDA["pd"]
    end
    subgraph B["node-b"]
        direction TB
        NB["backend node-b"] --> PGB[("postgres")]
        NB --> SB["nats<br/>domain node-b<br/>stream OUT_NODE_B"]
        NB -.-> PDB["pd"]
    end
    subgraph C["node-c"]
        direction TB
        NC["backend node-c"] --> PGC[("postgres")]
        NC --> SC["nats<br/>domain node-c<br/>stream OUT_NODE_C"]
        NC -.-> PDC["pd"]
    end

    A <== "mTLS link a-b" ==> B
    A <== "mTLS link a-c" ==> C
    B <== "mTLS link b-c" ==> C
```

## 4. Send flow

Steps 1 and 2 are implemented up to the publisher interface; the NATS
publisher, streams (step 2's `OUT_<NODE>`) and steps 4–5's consumers are
Planned. The inbox write of step 5 exists as `inbox.Process`.

1. **Write.** An API handler writes the business data and an `outbox` row in
   **one Postgres transaction**. `outbox.to_peer_ids` lists the target node(s);
   `NULL` means every peer. Handlers never call NATS.
2. **Relay.** A relay goroutine, woken by Postgres `LISTEN/NOTIFY` plus a 30 s
   safety tick, publishes outbox rows **in order** to the node's **own** NATS
   server, into stream `OUT_<NODE>` on `saga.<self>.>` (file storage, MaxAge 30
   days), with `Nats-Msg-Id = event_id`. On failure it retries with capped
   backoff. After the server confirms, it marks the rows published. The
   publish is local, so it works while the node is cut off.
3. **Targeted subjects.** One message per target in `to_peer_ids`:
   `saga.<from>.to.<to>.<type>`, e.g. `saga.node-a.to.node-b.patient.transfer`.
   Broadcasts use `saga.<from>.to.all.<type>`.
4. **Peer consumers.** For every peer, the receiver reads the peer's
   `OUT_<PEER>` stream through one **durable pull consumer named
   `to-<self>`**, filtered to `saga.<peer>.to.<self>.>` and
   `saga.<peer>.to.all.>`. The position is stored **on the sender's server**,
   so after any outage the receiver resumes exactly where it stopped.
5. **Apply.** The receiver inserts an `inbox` row (unique `event_id`) and
   stores the data **as its own** with `origin_peer_id` = sender, in **one
   transaction**, commits, and only then acks.

```mermaid
sequenceDiagram
    autonumber
    participant API as node-a API
    participant PGA as node-a postgres
    participant R as node-a relay
    participant SA as node-a nats, OUT_NODE_A
    participant CB as node-b consumer to-node-b
    participant PGB as node-b postgres

    API->>PGA: BEGIN, write data + outbox row (to_peer_ids = [node-b]), COMMIT
    PGA-->>R: NOTIFY (or 30 s tick)
    R->>SA: publish saga.node-a.to.node-b.patient.transfer, Nats-Msg-Id = event_id
    SA-->>R: stored
    R->>PGA: mark outbox row published
    CB->>SA: fetch (filter saga.node-a.to.node-b.>, saga.node-a.to.all.>)
    SA-->>CB: next messages after last acked position
    CB->>PGB: BEGIN, insert inbox(event_id), store data as own (origin_peer_id = node-a), COMMIT
    CB->>SA: ack
    Note over CB,SA: if the a-b link is down, fetch fails and is retried, messages wait in OUT_NODE_A
```

## 5. Membership and discovery

- **`peers` table** is a local projection of membership. It is filled from the
  static `PEERS` config now (node ID, NATS URL, gRPC URL per peer) and from PD
  later. No node is a coordinator.
- **PD (Planned)** stores metadata only: node ID, NATS URL, gRPC URL,
  certificate fingerprint, liveness lease and backup locations. Its leader is
  elected and can move. See [service-discovery.md](service-discovery.md).
- When membership changes, the node creates or removes its `to-<self>`
  consumers on peers and the permissions peers have on its own server.
- **PD without quorum:** nodes keep sending and receiving with their cached
  peer list; only membership changes wait.

## 6. Security and network

- **mTLS on every link.** A peer's client certificate is mapped to a NATS user
  with `verify_and_map`. That user may only:
  - use its own `to-<peer>` consumer, with its own filter
    (`saga.<self>.to.<peer>.>`, `saga.<self>.to.all.>`);
  - receive that consumer's deliveries.

  Peers can never publish to `saga.>` on another node's server, so no node can
  inject messages into another's stream. Peers cannot read messages addressed
  to other nodes.
- **Network.** By default nodes connect directly with firewall allowlists on
  the NATS, gRPC and PD ports. **WireGuard is optional**, for nodes behind NAT
  or that must not expose ports. See [networking.md](networking.md).
- **Backups** (WAL) go node to node over gRPC streams, not over NATS.

## 7. Failure scenarios

**Receiver offline.** Messages addressed to it wait in each sender's `OUT_`
stream. When it returns, its consumers resume from their stored positions.

**One pair link cut (a–b), others fine.** a and b keep exchanging with c.
Sends between a and b wait in their streams and are delivered when the link
returns.

**Partial partition (a reaches b, not c).** a's sends to c wait until the a–c
link returns. Nothing is forwarded through b.

**PD without quorum.** Sends continue with the cached peer list. Only
membership changes wait.

**Relay crash after publish, before marking published.** The row is published
again. Within the duplicate window, `Nats-Msg-Id` deduplication drops the copy.
Beyond it, the receiver's inbox drops it.

**Consumer crash before ack.** The sender's server redelivers. If the first
attempt committed, the inbox makes the retry a no-op.

**Receiver offline longer than the 30-day retention.** Undelivered sends older
than MaxAge expire from the sender's stream. The sender alerts on per-peer
consumer lag well before MaxAge, and expired sends are surfaced to the sender
as **failed** (Planned).

## 8. Trade-offs

- **Quadratic growth.** Links grow as N×(N−1)/2 and durable consumers as
  N×(N−1): 10 nodes means 45 links and 90 consumers.
- **Inbound connectivity is required** between nodes (firewall allowlists or
  WireGuard).
- **No forwarding** in partial partitions.
- **Requests fail when the peer is down.** There is no local copy to fall back
  to; the UI shows the data as unavailable.
- **Monitoring is per pair** (Planned): link status, per-peer consumer lag on
  each sender, `OUT_` stream size, and the age of the oldest unpublished outbox
  row.

## 9. Alternatives considered

| Option | Central point on data path | Offline publish | Connections for N nodes | Inbound ports | Verdict |
|---|---|---|---|---|---|
| **Direct links, standalone NATS per node** | No | Yes, to own server | N×(N−1)/2 | Yes | **Chosen** |
| Hub cluster + leaf per node | Yes, the hub | Yes, to own leaf | N | No | Suggested alternative |
| Relay publishes to a central server | Yes | No, outbox buffers | N | No | Rejected |
| Kafka | Yes, or a cluster per node | No, unless a cluster per node | — | Depends | Rejected |
| Postgres logical replication / CDC | No | WAL retained in slots | Per pair | Yes | Rejected |
| Raft/Paxos across nodes for data | No, but needs a majority | No, in a minority | — | Yes | Rejected |

**Hub cluster + one leaf per node (suggested alternative, not rejected).**
Each node runs a NATS leaf that connects outbound only to a shared 3-node hub
cluster. Messages are stored and forwarded through the hub, firewall rules are
simpler because nodes accept no inbound connections, and connections grow
linearly. It is not the default because the hub is a central point on the data
path. Worth revisiting if the network grows well beyond about 5–6 nodes, or if
hospital IT cannot allow inbound connections.

**Relay publishing directly to a central server.** Same centralization problem
as the hub, and the retry logic would live in our code instead of in NATS.

**Kafka.** A central Kafka cluster cannot accept publishes from an offline
node. A Kafka cluster per node plus MirrorMaker 2 is too heavy for a hospital
server room.

**Postgres logical replication / CDC.** Replication slots retain WAL during
long outages and can fill the disk. It also copies tables between nodes, which
contradicts "nodes never store other nodes' records".

**Raft/Paxos across nodes for data.** A partitioned node would be in the
minority and unable to write, which violates the offline requirement.

## Open questions

Mismatches between this design and the repo (see also
[ADR-005](adr/005-no-replicas-targeted-sends.md)):

1. **Dev stack runs the hub alternative.**
   - `deploy/nats/hub.conf` and `leaf.conf` exist.
   - Compose runs `nats-hub` on a shared `saga-wan` network.
   - The Makefile has `hub-stop`/`hub-start`, and the dev PKI issues a
     `nats-hub` cert.
   - There are no per-pair networks and no NATS links between nodes.
2. **JetStream domains.** Config, compose, `peers` and certificates use
   `node-a`, but the dev NATS leaves still run in domains `hospital_a`, etc.
   They change with the topology.
3. **`PEERS` addresses are not dialled yet.** `PEERS` fills `peers` at
   startup (`store.SyncPeers`); nothing connects to `grpc_addr` or `nats_url`
   until the NATS publisher, peer consumers and gRPC services exist.
4. **Streams, consumers, `verify_and_map`.** None exist in configs or Go code.
   Subjects are built (`outbox.Subjects`) but not published: the relay is not
   started by `cmd/node` until the NATS publisher exists.
5. **`inbox.origin_peer`.** The business tables now use `origin_peer_id`; the
   inbox column keeps its name `origin_peer` (the inbox was left unchanged).
6. **`peers` display and sync columns.** `status`, `latency_ms`,
   `sync_progress`, `last_sync_at` and the capacity columns are demo data
   (`profile_is_demo` for other nodes), to be replaced by PD leases, consumer
   lag and gRPC requests.
7. **`workflow_runs` across nodes.** A run received from another node
   references `workflows(id)`, a row that only exists on the defining node.
   Decide how received runs refer to their workflow before runs are sent.
8. **Permission updates on membership change.** Users defined in the NATS
   config file change only on a config reload. The choice is between config
   reload and auth callout, and it is not decided.
