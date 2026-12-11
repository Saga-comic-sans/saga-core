# NATS architecture: targeted sends between nodes

## Design principle

**saga has no central node.** No node, central server or shared service sits on
the data path between two other nodes. There is no central server, no leaf node and no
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
> relay and the inbox helper ([events.md](events.md)), and the direct mesh: one
> standalone NATS server per node with mTLS and `verify_and_map` permissions,
> the `OUT_<NODE>` stream and `to-<peer>` consumers, the NATS publisher and the
> peer consumers (`backend/internal/node/natsio`, `deploy/nats/entrypoint.sh`).
> Membership, consumers and peer permissions follow PD (#30,
> [ADR-006](adr/006-nats-permissions-follow-pd.md)), and the workflow and
> network-request handlers. **Planned:** the other business event handlers. See [Open questions](#open-questions).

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

- **`peers` table** is a local projection of PD membership, reconciled from
  the node's PD snapshot (profile, addresses, online or offline); removed and
  revoked members get `removed_at`. Rows are never deleted. No node is a
  coordinator. A static `PEERS` list (`PEERS_STATIC=true`) remains for tests
  and dev setups without PD only.
- **PD** stores metadata only: node ID, addresses, profile, certificate
  fingerprint, liveness lease. Its leader is elected and can move. See
  [service-discovery.md](service-discovery.md).
- When membership changes, the node's reconciler creates or deletes the
  `to-<peer>` consumers on its own stream, starts or stops its peer
  connections, and rewrites the peer users of its own NATS server, which
  reloads ([ADR-006](adr/006-nats-permissions-follow-pd.md)). A down member
  keeps its consumer and its access.
- **PD without quorum:** nodes keep sending and receiving with their cached
  snapshot (`/healthz` `cluster.source = cache`); only membership changes wait.

## 6. Security and network

- **mTLS on every link.** Each NATS server requires TLS 1.3 and a client
  certificate chaining to the root (`verify_and_map: true`). The client's DNS
  SAN is its NATS user:
  - `grpc.<self>.saga`, the node's own backend: full permissions on its own
    server;
  - `grpc.<peer>.saga`, each approved member's backend (rendered from the PD
    snapshot by the node backend into `users.conf`, reloaded by NATS): only

    | Direction | Subject |
    |---|---|
    | publish | `$JS.API.CONSUMER.INFO.OUT_<SELF>.to-<peer>` |
    | publish | `$JS.API.CONSUMER.MSG.NEXT.OUT_<SELF>.to-<peer>` |
    | publish | `$JS.ACK.OUT_<SELF>.to-<peer>.>` |
    | subscribe | `_INBOX.>` |

    Everything else is denied: a peer cannot publish to `saga.>`, read another
    peer's consumer or create consumers. A connection without a client
    certificate is refused.
- **The sender creates the consumers.** At startup each node creates its own
  stream; the reconciler then creates one durable consumer `to-<peer>` per
  approved member on it and deletes the consumers of removed and revoked
  members, so peers never need create permissions.
- **Network.** By default nodes connect directly with firewall allowlists on
  the NATS, gRPC and PD ports. **WireGuard is optional**, for nodes behind NAT
  or that must not expose ports. See [networking.md](networking.md).
- **Backups** (WAL) go node to node over gRPC streams, not over NATS.

### Streams, consumers and poison messages

| Item | Setting |
|---|---|
| Stream `OUT_<NODE>` | subjects `saga.<node>.>`, file storage, limits retention, MaxAge 30 days, duplicate window 2 minutes |
| Consumer `to-<peer>` | durable pull; filters `saga.<self>.to.<peer>.>` and `saga.<self>.to.all.>`; explicit ack; unlimited deliveries; ack wait 30 s |
| Publisher | `natsio.Publisher`: `jetstream.Publish` with `Nats-Msg-Id` = the outbox message id |
| Peer consumer | `natsio.PeerConsumer` per peer: fetches batches from `to-<self>` on the peer's server, decodes the envelope, checks origin = peer and target = self or `all`, runs `inbox.Process` with the handler registered for the type, and acks (double ack) only after it returns without error |

A transient error (database, network) is retried with a short `Nak` delay and
no limit. A message that cannot succeed (invalid envelope, wrong origin or
target, unknown type, unknown origin, clock drift) is retried 5 times; on the
5th delivery it is recorded in `dead_letters` and terminated, so it never
blocks the consumer. Later messages keep flowing meanwhile.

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

1. **`inbox.origin_peer`.** The business tables use `origin_peer_id`; the
   inbox column keeps its name `origin_peer` (the inbox was left unchanged).
2. **`peers` display and sync columns.** `status`, `latency_ms`,
   `sync_progress`, `last_sync_at` and the capacity columns are demo data
   (`profile_is_demo` for other nodes), to be replaced by PD leases, consumer
   lag and gRPC requests.
3. **`workflow_runs` across nodes.** Decided in
   [ADR-007](adr/007-workflow-definitions-published-to-peers.md): definitions
   are published to peers and stored there as read-only copies, so a received
   run references the local copy.
4. **Business handlers.** `ping`, `workflow.published`, `workflow.archived`,
   `run.created`, `run.answered` and `run.fulfilled` have handlers ([events](events.md)); other product events are terminated as
   unknown types until their handlers exist.
