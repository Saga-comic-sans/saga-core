# NATS architecture: a hub cluster with one leaf node per hospital

This document explains how saga hospitals exchange events, why we chose a NATS
hub with one leaf node per hospital, and what happens when links fail.
For the overall system, see [architecture.md](architecture.md).

> **Status.** The dev topology exists in the repo: one hub server, three leaf
> nodes, JetStream domains and mTLS on every leaf ↔ hub link
> (`deploy/nats/`, `deploy/compose/docker-compose.yml`). Everything about
> streams, the outbox relay, the consumer and the inbox is **Planned**: no
> streams are defined yet and the node does not publish or consume events.
> The 3-node hub cluster for production is also **Planned**.

## 1. The problem

Hospitals must exchange events such as "patient created" or "patient updated".
Three constraints shape the design:

- **Any hospital can lose its WAN link** for minutes or for days.
- **No event may be lost**, and applying an event twice must never produce a
  double effect.
- **A hospital must never block on the network.** Local care continues with
  local data, whatever the state of the WAN, the hub or the other hospitals.

So inter-hospital sync is asynchronous and eventually consistent. What we need
is a way to buffer events at the source while offline, forward them when the
link returns, and track exactly where each receiving hospital is in the stream.

## 2. Topology

- **One NATS server per hospital**, running as a *leaf node* inside the
  hospital's LAN, with JetStream enabled in its **own JetStream domain**
  (`hospital_a`, `hospital_b`, `hospital_c`).
- **One shared hub.** In local dev it is a single server (JetStream domain
  `hub`). In production it is a 3-node NATS cluster with JetStream streams
  replicated three times (R3) — **Planned**.
- Each leaf opens a **leafnode connection** to the hub. The connection uses
  **mutual TLS**: the hub's leafnode listener has `verify: true` and only
  accepts certificates signed by the saga CA.

It is one NATS server per hospital, not two. The hub is shared by everyone.

```mermaid
flowchart TB
    subgraph HUB["NATS hub - domain: hub"]
        H["hub server<br/>(3-node cluster, R3 in production)<br/>stream HOSPITAL_EVENTS"]
    end

    subgraph A["hospital a - LAN"]
        NA["node-a"] --> LA["nats-a leaf<br/>domain: hospital_a<br/>stream OUT_HOSPITAL_A"]
    end
    subgraph B["hospital b - LAN"]
        NB["node-b"] --> LB["nats-b leaf<br/>domain: hospital_b<br/>stream OUT_HOSPITAL_B"]
    end
    subgraph C["hospital c - LAN"]
        NC["node-c"] --> LC["nats-c leaf<br/>domain: hospital_c<br/>stream OUT_HOSPITAL_C"]
    end

    LA <-- "leafnode link, mTLS" --> H
    LB <-- "leafnode link, mTLS" --> H
    LC <-- "leafnode link, mTLS" --> H
```

### Why separate JetStream domains

A leaf and the hub both run JetStream in the same account. Without domains
their JetStream APIs would collide. With domains, each server has its own API
prefix: `$JS.hospital_a.API.>` for hospital a, `$JS.hub.API.>` for the hub.
A hospital's node talks to its local JetStream by default, so local publishes
never depend on the hub. When the node or the hub needs another domain's
streams, it addresses them through that domain's prefix.

## 3. Event flow (Planned)

1. **Write.** An API handler writes the business data and an `outbox` row in
   **one Postgres transaction**. Handlers never talk to NATS. If the
   transaction commits, the event exists; if it rolls back, neither does.
2. **Relay.** A relay goroutine inside the node wakes on Postgres
   `LISTEN/NOTIFY` (a trigger on outbox insert) and on a 30 s safety tick. It
   publishes unpublished outbox rows **to the local leaf only**, on subject
   `saga.<hospital_id>.<aggregate>.<event>` (for example
   `saga.hospital_a.patient.created`), with header `Nats-Msg-Id = event_id`,
   then marks the rows published.
3. **Local stream.** The leaf stores the messages in a local stream
   `OUT_<HOSPITAL>` (file storage, MaxAge 30 days).
4. **Hub sourcing.** The hub stream `HOSPITAL_EVENTS` *sources* from every
   hospital's `OUT_<HOSPITAL>` across JetStream domains, using the external API
   prefix `$JS.<domain>.API`. Sourcing is pull-based and tracks the last
   sequence it copied, so after a disconnect it resumes where it stopped.
5. **Consume.** Each hospital's node reads `HOSPITAL_EVENTS` with a
   **durable consumer** named `hospital-<id>`; JetStream stores its position.
   The node skips events whose origin is itself. It applies each remaining
   event in one transaction together with an `inbox` row whose primary key is
   the `event_id`, and **acks only after commit**. A replica is overwritten
   only if the incoming `version` is newer than the stored one.

The sequence below follows one event from hospital a to hospital b, with
hospital a offline for a while.

```mermaid
sequenceDiagram
    autonumber
    participant API as node-a API
    participant PGA as postgres-a
    participant R as node-a relay
    participant LA as nats-a leaf (OUT_HOSPITAL_A)
    participant HUB as hub (HOSPITAL_EVENTS)
    participant CB as node-b consumer
    participant PGB as postgres-b

    API->>PGA: BEGIN, insert patient + outbox row, COMMIT
    PGA-->>R: NOTIFY outbox
    rect rgb(255, 235, 235)
        Note over LA,HUB: hospital a WAN link is down
        R->>LA: publish with Nats-Msg-Id = event_id
        LA-->>R: ack (stored locally)
        R->>PGA: mark outbox row published
        Note over API,LA: hospital a keeps working, events accumulate in OUT_HOSPITAL_A
    end
    Note over LA,HUB: link restored
    HUB->>LA: sourcing resumes from last copied sequence
    LA-->>HUB: missed events
    CB->>HUB: fetch (durable consumer hospital-hospital_b)
    HUB-->>CB: event from hospital_a
    CB->>PGB: BEGIN, insert inbox(event_id), upsert replica if version is newer, COMMIT
    CB->>HUB: ack
```

## 4. Delivery guarantees

NATS JetStream gives **at-least-once** delivery: a message can arrive more
than once, never zero times once stored. The inbox turns that into
**effectively-once application**: the effect happens exactly once even if the
message is delivered several times. Two mechanisms are involved, and both are
needed:

- **`Nats-Msg-Id` deduplication** happens when a message is *stored*. If the
  relay publishes, crashes before marking the row published, and publishes
  again, the stream drops the second copy — but only within the stream's
  duplicate window (2 minutes by default). It does nothing for redeliveries to
  a consumer.
- **The inbox** happens when an event is *applied*. It catches everything the
  dedup window cannot: a re-publish after the window expired, a redelivery
  because an ack was lost, or a consumer that crashed after commit but before
  ack. The unique `event_id` makes the second insert fail, so the event is
  skipped and acked.

The **version check** handles a third problem: ordering. After retries, an
older event can arrive after a newer one. Because a replica is only replaced
when the incoming version is greater, stale data can never overwrite fresh
data.

## 5. Failure behavior

| Scenario | What happens | How it recovers |
|---|---|---|
| **Hospital WAN down** | Local writes continue. The relay still publishes to the local leaf, so events accumulate in `OUT_<HOSPITAL>`. Other hospitals stop receiving that hospital's events. | On reconnect the hub resumes sourcing automatically. The hospital's durable consumer resumes from its last acked position. |
| **Hub down** | Every hospital keeps working locally and keeps publishing to its leaf. Only inter-hospital sync pauses. | When the hub returns, sourcing and consumers resume from their stored positions. |
| **Relay crashes after publish, before marking published** | The row is still unpublished, so the relay publishes it again. | Within the dedup window the stream drops the copy. After it, the receiver's inbox drops the duplicate. |
| **Consumer crashes before ack** | The transaction either committed or rolled back. Either way the message was not acked. | JetStream redelivers. If the first attempt committed, the inbox makes the retry a no-op. |
| **Out-of-order delivery after retries** | An older version may arrive after a newer one. | The version check ignores it. |
| **Outage longer than retention (30 days)** | Events older than MaxAge are removed from `OUT_<HOSPITAL>` before the hub could source them. | Not automatic: needs monitoring and the planned reconciliation job. |

The repo already makes link failures visible quickly: hub and leaves set
`ping_interval: "5s"` and `ping_max: 3`, so a silently dropped leafnode link
is detected as stale in about 15 seconds instead of the 2-minute default.

## 6. Why this design: alternatives considered

| Option | Offline publish | Who handles retry and resume | Local event bus | Weight per hospital | Verdict |
|---|---|---|---|---|---|
| Relay publishes directly to the hub | Buffered in the Postgres outbox only | Our code | No | None extra | Rejected |
| Kafka | Not to a central cluster | Kafka + MirrorMaker 2 | Only with a cluster per site | Heavy | Rejected |
| Postgres logical replication / CDC | WAL retained in replication slots | Postgres | No | Low, but risky | Rejected |
| Raft/Paxos across hospitals | Blocked in a minority partition | Consensus | No | Medium | Rejected |
| **Leaf per hospital + hub cluster** | **Always, to the local leaf** | **NATS** | **Yes** | **One small binary** | **Chosen** |

**Relay publishes directly to the hub.** This is simpler and removes one
component; the Postgres outbox still buffers while offline. We rejected it
because retry and backoff logic would live in our code, there would be no local
event bus for in-hospital consumers, and resumption would not be handled by NATS.

**Kafka.** Offsets work well, but a central Kafka cluster cannot accept
publishes from an offline hospital. Fixing that needs a Kafka cluster in every
hospital plus MirrorMaker 2, which is too heavy for a hospital server room.
Hospital event volume does not need Kafka's throughput.

**Postgres logical replication / CDC between hospitals.** Replication slots
retain WAL until the subscriber catches up. During a long outage that WAL can
fill the disk of the sending hospital. It also couples hospitals at the
database level instead of through explicit event contracts.

**Raft or Paxos across hospitals for data.** A partitioned hospital would be in
the minority and could not write. That breaks the offline requirement. In CAP
terms, between hospitals we choose availability and partition tolerance.

**Chosen: leaf per hospital + hub cluster.** Store-and-forward is built into
NATS (local stream + sourcing), local publishes always succeed, each site runs
one lightweight binary, durable consumers track each hospital's position, and
every link uses mTLS.

## 7. Trade-offs

- **One more component per hospital.** Each site runs and monitors a NATS
  server. Cross-domain sourcing is the trickiest part of the configuration.
- **Eventual consistency.** Data from other hospitals can be stale. The UI
  shows `last_synced_at` on replicas so staff can see how fresh it is.
- **Retention bounds the outage we can absorb.** The 30-day MaxAge must exceed
  the longest expected outage; anything longer needs the planned
  reconciliation job.

## 8. Operations (Planned)

What to monitor:

- **Leaf ↔ hub connection status** per hospital (the hub's monitoring endpoint
  `/leafz` on port 8222 already lists connected leaves).
- **`OUT_<HOSPITAL>` stream size** per hospital: growth means the hub is not
  sourcing.
- **Consumer lag** of each `hospital-<id>` durable consumer.
- **Age of the oldest unpublished outbox row**: growth means the relay is stuck.

Failure drills that exist today in the `Makefile`:

| Command | Effect |
|---|---|
| `make partition H=a` | Disconnects hospital a's `nats`, `node` and `pd` containers from the `saga-wan` network |
| `make heal H=a` | Reconnects them with their DNS aliases |
| `make hub-stop` / `make hub-start` | Stops / starts the hub container |

## Open questions

1. **Topology status.** This design labels the topology as Planned, but the dev
   part already exists: single hub server, three leaves, JetStream domains and
   mTLS on leafnode links. Only the production 3-node hub cluster and the
   streams are missing.
2. **Consumer naming.** With `HOSPITAL_ID=hospital_a` (as in the compose file),
   the durable name `hospital-<id>` becomes `hospital-hospital_a`. Should the
   name use the id directly, or should `HOSPITAL_ID` be `a`?
3. **Comment in `deploy/nats/leaf.conf`.** It says store-and-forward resumes
   when the WAN comes back, implying the leafnode link buffers messages. In
   this design buffering comes from the `OUT_<HOSPITAL>` stream and hub
   sourcing; core NATS messages over a down leafnode link are not stored.
4. **Hub client port.** `hub.conf` requires mTLS on the client port (4222) and
   says only admin tooling connects there. Which tool creates the
   `HOSPITAL_EVENTS` stream, and with which certificate, is not decided.
