# saga architecture

saga is a distributed hospital management system. Every hospital runs its own
standalone stack and must keep working fully offline, because WAN outages are
expected. Hospitals are linked over a network to exchange some data, such as
patient records and transfers between hospitals.

This document covers the overall design and the repository layout. Other
design documents:

- [nats-architecture.md](nats-architecture.md): event exchange between nodes.
- [pki-and-mtls.md](pki-and-mtls.md): certificate hierarchy and mTLS.
- [service-discovery.md](service-discovery.md): PD, member records, liveness.
- [node-lifecycle.md](node-lifecycle.md): bootstrap, join, restart, removal.
- [networking.md](networking.md): network layers, firewall, WireGuard.
- [adr/](adr/): architecture decision records.

> **Status.** The repo is at the scaffolding stage. Containers, networks, PKI,
> NATS topology (dev) and tooling exist; business logic does not. Every section
> marks what is **Planned**. See the [status table](#status) at the end.

## Goals

- **Local-first hospitals.** A hospital never stops working because of the
  network, another hospital or the metadata service.
- **Safe data exchange.** No lost sends and no double effects.
- **No single point of failure for patient care.** No central node sits on the
  data path, and PD can fail without stopping care inside any hospital.
- **Auditable.** Cross-hospital access can be traced.
- **Secure by default.** Private CA and mutual TLS on every inter-hospital link.

## Core rules

- **No cross-hospital consensus for patient data.**
- **Nodes never store other nodes' records.** No replicas, no version checks
  between nodes, no `last_synced_at`. Data crosses nodes in two ways:
  - **Requests** (gRPC over mTLS): live reads, shown and not stored. If the
    peer is unreachable, the data is shown as unavailable.
  - **Sends** (NATS JetStream): targeted and queued until the receiver is
    online. The receiver stores the data as its own, with `origin_peer_id` set
    to the sender.
- **Node IDs** are `node-a`, `node-b`, `node-c` everywhere (config `NODE_ID`).
- **Membership:** `peers` is a local projection: this node from `NODE_ID`, the
  others from PD membership (watched and cached by each backend). No coordinator node. See
  [ADR-005](adr/005-no-replicas-targeted-sends.md).
- **UUIDv7 ids.** Time-ordered, generated anywhere without coordination.
- **Self-describing events.** Every event carries `event_id`, `origin`,
  `aggregate`, `aggregate_id`, `version`, `hlc` (Hybrid Logical Clock),
  `type`, `schema_version` and `data`.
- **Outbox/inbox for every send.**
- **The app never blocks on a peer or on PD.**

## One hospital and its links

```mermaid
flowchart LR
    subgraph HOSP["hospital a - LAN (saga-hospital-a network)"]
        WEB["web<br/>Vite + React (mock data)"] -.->|"HTTP (planned)"| NODE["node<br/>Go: API, relay, consumer"]
        NODE -->|SQL| PG[("postgres<br/>source of truth")]
        MIG["migrate<br/>goose, one-shot"] -->|schema| PG
        NODE -->|publish / consume| NATS["nats, standalone<br/>JetStream domain node-a"]
        NODE -.->|cached member list| PD["pd<br/>metadata, Raft (planned)"]
    end

    subgraph PEERS["other nodes"]
        PNODE["node-b, node-c backends"]
        PNATS["node-b, node-c nats"]
        PPD["pd b, pd c"]
    end

    NODE <-->|"consumers on peers' OUT_ streams, mTLS (planned)"| PNATS
    NODE <-->|"gRPC requests, mTLS (planned)"| PNODE
    PD <-->|"Raft, mTLS (planned)"| PPD
```

## Components

**postgres.** PostgreSQL 16 is each hospital's source of truth. The schema is
managed by goose migrations in `backend/db/migrations`, and Go code accesses it
through sqlc-generated queries on pgx/v5.

**node (Go).** The backend of one hospital. It serves the HTTP API used by
`web`, runs a gRPC server and client for live requests between nodes, and runs
two background parts: the outbox **relay** and the **peer consumers** (Planned).
Today it connects to Postgres and to its local NATS server (a leaf in the dev
stack) and reports both in `GET /healthz`.

**web (Vite + React).** The hospital's user interface, a single-page app
served as static files. Today it runs entirely on in-memory mock data
(`web/src/mocks`) behind an async API layer (`web/src/api`), and does not call
the node. Wiring that layer to the node API is Planned.

**gRPC (Planned).** Used for live requests such as `GetPatient` to the node
that holds the record, always with deadlines. The result is shown, not stored.
If the call fails, the data is reported as unavailable; there is no local copy
to fall back to. Changes on another node never use a blocking call: they go
through sends or through sagas (workflows).

**PD (Planned).** A metadata service, one per hospital, always a separate
container. PD instances form a Raft cluster (go.etcd.io/raft/v3) that stores
**metadata only**: node IDs, NATS and gRPC URLs, certificate fingerprints,
liveness leases and backup locations. It never stores patient data.

- 3–5 voters; the other hospitals' PDs join as learners.
- PreVote and CheckQuorum, election timeouts tuned for WAN latency.
- WAL and snapshots on a persistent volume.
- A PD in a minority partition serves stale reads and rejects writes. Nodes
  cache the last known cluster view, so a hospital keeps working.

Raft fits here because metadata changes rarely and can wait for a majority.
It does not fit patient data: a partitioned hospital would be in the minority
and unable to write.

Today PD is a stub: it serves `GET /healthz` and checks that its data
directory, a named Docker volume reserved for the Raft WAL and snapshots, is
writable.

**NATS.** Each node runs one standalone NATS server with JetStream in its own
domain (`node-a`). There is no central server, no leaf node and no NATS cluster. The relay
publishes only to the local server, into `OUT_<NODE>`, on targeted subjects
`saga.<from>.to.<to>.<type>` (or `.to.all.` for broadcasts). Each peer reads
through a filtered durable consumer `to-<peer>` over a direct mTLS link. The
full flow, permissions, failure behavior and alternatives are in
[nats-architecture.md](nats-architecture.md).

**Security.**

- Private CA, mutual TLS on all inter-hospital traffic: NATS (in place,
  `verify_and_map` permissions), PD and backups (in place), gRPC (Planned).
- `deploy/pki/pki.sh` (`make certs`) builds the **dev-only** per-node PKI: an
  offline root, one name-constrained intermediate per node, and 30-day
  `grpc`, `nats`, `pd` and `backup` certificates per node.
  `internal/platform/mtls` builds the TLS 1.3 configs from them. NATS and the
  node backend, PD and the backup agent use them; gRPC does not yet. See
  [pki-and-mtls.md](pki-and-mtls.md#development).
- Audit log for cross-hospital reads (Planned).
- Encryption at rest (Planned).

**Backups.** Per hospital, Postgres archives WAL through `saga-backup push`
into a local queue and `pg_basebackup` takes base backups; the backup agent
encrypts every file with the owner's age key, signs it, and pushes it over
gRPC streams (not NATS) to RF peer nodes chosen by rendezvous placement over
PD members, so peers store them but cannot read them. PD keeps placement
metadata only. Restore is Planned. See [backups.md](backups.md).

## Security and membership (Planned)

- **Identity** ([pki-and-mtls.md](pki-and-mtls.md)). An offline root CA signs
  one intermediate CA per node, name-constrained to that node's names. Each
  node's intermediate signs short-lived certificates for its gRPC, NATS and PD
  services. Revoking a node means adding its intermediate to a revocation list
  in PD. See [ADR-001](adr/001-offline-root-per-node-intermediate.md).
- **Discovery** ([service-discovery.md](service-discovery.md)). PD stores one
  record per node (addresses, CA fingerprint, status, lease). Nodes watch
  their local PD, cache the member list on disk, and create or delete NATS
  consumers and permissions as members are approved or revoked. PD is never on
  the data path.
- **Lifecycle** ([node-lifecycle.md](node-lifecycle.md)). One node bootstraps
  with `PD_BOOTSTRAP=true`. New nodes join as learners through a seed; the PD
  leader approves them if their certificate chain is valid. Signing the
  intermediate is the approval. Seeds come from a signed provisioning bundle.
  See [ADR-002](adr/002-certificate-based-auto-approval.md) and
  [ADR-003](adr/003-seeds-in-provisioning-bundle.md).
- **Networking** ([networking.md](networking.md)). Five layers: identity,
  reachability, mTLS, discovery, data. By default nodes connect directly with
  firewall allowlists; WireGuard is optional. See
  [ADR-004](adr/004-wireguard-optional.md).

## Data flow (Planned)

1. An API handler writes business data and an `outbox` row in one
   transaction. `to_peer_ids` names the target node(s).
2. The relay publishes the row to the node's own NATS server, stream
   `OUT_<NODE>`, subject `saga.<from>.to.<to>.<type>`, with
   `Nats-Msg-Id = event_id`.
3. Each target reads it through its durable consumer `to-<self>` on the
   sender's server, filtered to messages addressed to it or to `all`.
4. The target inserts an `inbox` row and stores the data as its own in one
   transaction, then acks.

Details: [nats-architecture.md § Send flow](nats-architecture.md#4-send-flow-planned).

## Consistency model

The CAP theorem says that during a network partition a distributed system must
choose between consistency (every read sees the latest write) and availability
(every request gets an answer).

- **Inside a hospital we choose CP.** There is one Postgres, so every read
  sees the latest committed write. Local high availability with Raft may come
  later; it stays inside one hospital's LAN.
- **Between hospitals we choose AP.** A hospital cut off from the others must
  keep admitting and treating patients, so it cannot wait for anyone's
  agreement. Writes stay local, and other hospitals converge once events
  arrive.

AP is safe because nodes never share records. Each node writes only its own
data. A send hands data over and the receiver stores it as its own, so two
nodes never write the same record and there are no versions to merge.

## Monorepo structure

saga lives in one repository. All backend code sits in `backend/`: one Go
module (`github.com/hikiuzrx/saga`) with two binaries, `cmd/node` and
`cmd/pd`. The frontend (`web/`), deployment files (`deploy/`) and docs stay
at the repository root, next to a `Makefile` that drives the whole stack.

A monorepo keeps the contracts between hospitals (protobuf services and event
schemas) next to the code that produces and consumes them, so a contract
change and its implementation land in the same commit. `backend/proto/` and
`backend/events/` sit at the top of the backend because they are those
contracts. They are not internal details of either binary.

```text
.
├── backend/                   all Go code: one module, two binaries
│   ├── cmd/
│   │   ├── node/              hospital backend binary (stub: /healthz with DB + NATS status)
│   │   └── pd/                metadata service binary (stub: /healthz with data-dir check)
│   ├── internal/
│   │   ├── node/
│   │   │   ├── api/           HTTP API for web
│   │   │   ├── grpc/          gRPC server and clients for live requests
│   │   │   ├── domain/        domain model (patients, events)
│   │   │   ├── store/         transaction helpers around the generated queries
│   │   │   ├── outbox/        relay: outbox rows to the local NATS server
│   │   │   ├── inbox/         peer consumers: sends applied idempotently
│   │   │   └── workflow/      sagas for cross-hospital use cases
│   │   ├── pd/
│   │   │   ├── raftnode/      Raft node (go.etcd.io/raft/v3)
│   │   │   ├── transport/     Raft messages between PDs over mTLS
│   │   │   ├── fsm/           metadata state machine
│   │   │   └── api/           admin and membership API
│   │   ├── platform/
│   │   │   ├── config/        env-based config for node (implemented)
│   │   │   ├── log/           slog JSON logger (implemented)
│   │   │   ├── mtls/          TLS 1.3 mTLS configs, peer identity, hot reload (implemented)
│   │   │   ├── hlc/           Hybrid Logical Clock
│   │   │   └── ids/           identifiers (points to pkg/uuid)
│   │   └── database/
│   │       ├── queries/       sqlc input queries (none yet)
│   │       └── sqlc/          sqlc generated code (none yet)
│   ├── pkg/
│   │   ├── env/               typed env-var reader (implemented)
│   │   ├── uuid/              UUIDv7 helpers on google/uuid (implemented)
│   │   └── json/              HTTP JSON helpers (implemented)
│   ├── db/migrations/         goose migrations, also sqlc's schema (empty)
│   ├── proto/                 protobuf contracts: node/v1, pd/v1 (placeholder Ping)
│   ├── gen/                   generated protobuf/gRPC Go code (committed)
│   ├── events/v1/             event JSON schemas (empty)
│   ├── test/
│   │   ├── integration/       integration tests (empty)
│   │   └── chaos/             failure tests (empty)
│   ├── docker/                Dockerfiles: node, pd, migrate (build context backend/)
│   ├── go.mod, go.sum         Go module
│   ├── sqlc.yaml              sqlc config (pgx/v5, uuid as google/uuid.UUID)
│   └── buf.yaml, buf.gen.yaml protobuf lint and generation config
├── web/                       Vite + React app (TypeScript, mock data)
├── deploy/
│   ├── compose/               docker-compose.yml: 3 nodes, NATS linked directly over pair networks
│   ├── docker/                web Dockerfile (build context web/)
│   ├── nats/                  entrypoint.sh: per-node NATS config; peer users written by the backend from PD, reloaded
│   ├── pki/                   pki.sh (per-node dev PKI); output in pki/out, gitignored
│   ├── postgres/              pg_hba.conf (replication for pg_basebackup)
│   └── backup/                reserved (the agent is backend/cmd/backup)
├── docs/                      this document, nats-architecture.md, adr/000-template.md
└── Makefile                   developer workflow for the whole stack
```

The packages under `internal/node` and `internal/pd` contain only a package
comment today. They fix where each piece will live.

The package for cross-hospital sagas is called `workflow`, not `saga`, to
avoid confusion with the product name.

## Local development

`deploy/compose/docker-compose.yml` models the whole network on one machine:

- **Three nodes** (a, b, c). Each has `postgres`, a standalone `nats`, a
  one-shot `migrate`, a one-shot `certs` (copies the backend's certificate
  into its volume), `node`, `pd` and `web`.
- **One private network per node** (`saga-hospital-a`, ...) carrying all of
  that node's services.
- **One network per pair of nodes** (`saga-wan-ab`, `saga-wan-ac`,
  `saga-wan-bc`) playing the WAN links. Each node's `nats` and `node` join the
  pairs they belong to, with the aliases `nats.<node>.saga` and
  `grpc.<node>.saga` that the certificates name.

Failures are simulated by changing what is attached to the pair networks:

- `make partition H=a` disconnects node a's `nats` and `node` from all its
  pair networks; `make heal H=a` reconnects them with their aliases.
- `make cut A=a B=b` / `make link A=a B=b` cut and restore one pair link.
- `backend/test/chaos` (`go test -tags chaos ./test/chaos/` in `backend/`)
  runs the mesh tests against the running stack.

Other targets: `make certs`, `make gen` (sqlc and buf through Docker images),
`make build`, `make up` (waits until healthy), `make down`, `make clean`
(also deletes volumes), `make logs [S=service]`, `make status`, `make test`,
`make migrate-new NAME=...`. The README lists host ports.

## Status

| Component | Status | What exists |
|---|---|---|
| Repo layout, Makefile, compose, Dockerfiles | Implemented | 3-node dev stack with healthchecks and pair networks |
| Standalone NATS per node, direct mTLS links, `verify_and_map` | Implemented | `deploy/nats/entrypoint.sh`, compose pair networks |
| Stream `OUT_<NODE>`, targeted subjects, `to-<peer>` consumers | Implemented | `natsio.Setup` at startup |
| NATS publisher, peer consumers, dead letters | Implemented | `backend/internal/node/natsio`; `backend/test/chaos` |
| `NODE_ID`, membership | Implemented | `internal/node/cluster` watches PD and reconciles `peers`; `PEERS` only with `PEERS_STATIC=true` (dev and tests) |
| No-replica schema (`origin_peer_id`, local `version`) | Implemented | Migration `00012`, [ADR-005](adr/005-no-replicas-targeted-sends.md) |
| Postgres + goose migrate | Scaffolded | Runs, no migrations yet |
| sqlc | Scaffolded | Config only, no queries |
| node | Scaffolded | `/healthz` with DB and NATS status |
| Outbox, relay, peer consumers, inbox | Implemented | `outbox`, `inbox`, `natsio`; only the `ping` event has a handler |
| gRPC (`GetPatient`, fallback) | Scaffolded | Placeholder `Ping` protos and generated code, no server |
| `internal/platform/mtls` | Implemented | TLS 1.3 configs, revocation hook, `RequireService`, `PeerNodeID`, hot reload; tested |
| mTLS wired into NATS | Implemented | node backend and NATS servers |
| mTLS wired into gRPC, PD, backup agent | Planned | — |
| PD | Scaffolded | `/healthz`, data-dir volume |
| PD Raft | Planned | — |
| Root CA + per-node intermediates, short-lived service certs | Implemented (dev) | `deploy/pki/pki.sh`, `make certs`; automatic renewal Planned |
| PD member records, leases, watches, revocation list | Planned | — |
| Bootstrap flag, `Join`, auto-approval, provisioning bundle | Planned | — |
| Firewall allowlists (nftables from PD), optional WireGuard | Planned | — |
| web | Scaffolded | Vite + React UI on in-memory mock data; not wired to the node |
| HLC, event schemas | Planned | Empty package and folder |
| Sagas (`workflow`) | Planned | — |
| Backups | Planned | — |
| Audit log, encryption at rest | Planned | — |
| Outbreak surveillance ([design](outbreak-surveillance.md)) | Implemented (local only) | Detector, alerts, API, screens per hospital; alerts are not sent between hospitals yet |
| Failure drills (`partition`, `heal`, `cut`, `link`) | Implemented | Makefile targets; `backend/test/chaos` |
| Automated tests | Planned | `backend/test/` folders are empty |

## Open questions

1. **Two id packages.** `internal/platform/ids` exists (package comment only)
   alongside `pkg/uuid`, which already implements UUIDv7. Should `ids` be
   removed or become the only entry point?
2. **Two store locations.** sqlc generates into `internal/database/sqlc`
   (configured in `sqlc.yaml`), while `internal/node/store` is described as the
   wrapper around generated queries. Is the split intended, with `store` for
   transaction helpers and `database/sqlc` for generated code?
3. **PD transport today.** PD's `/healthz` is plain HTTP inside the hospital
   network, and its port is published on the host. The design puts PD traffic
   under mTLS. Should the admin endpoint also be mTLS once Raft lands?
