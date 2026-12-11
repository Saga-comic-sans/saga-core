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
  network, the hub, another hospital or the metadata service.
- **Safe data exchange.** No lost events, no double effects, no stale data
  overwriting fresh data.
- **No single point of failure for patient care.** Shared infrastructure (hub,
  PD) can fail without stopping care inside any hospital.
- **Auditable.** Cross-hospital access can be traced.
- **Secure by default.** Private CA and mutual TLS on every inter-hospital link.

## Core rules

- **No cross-hospital consensus for patient data.**
- **Single-writer ownership.** Each record has a `home_hospital_id`. Only the
  home hospital writes it. Other hospitals hold read-only replicas with a
  `last_synced_at` timestamp.
- **UUIDv7 ids.** Time-ordered, generated anywhere without coordination.
- **Self-describing events.** Every event carries `event_id`, `origin`,
  `aggregate`, `aggregate_id`, `version`, `hlc` (Hybrid Logical Clock),
  `type`, `schema_version` and `data`.
- **Outbox/inbox for every inter-hospital event.**
- **The app never blocks on the hub or on PD.**

## One hospital and its links

```mermaid
flowchart LR
    subgraph HOSP["hospital a - LAN (saga-hospital-a network)"]
        WEB["web<br/>Vite + React (mock data)"] -.->|"HTTP (planned)"| NODE["node<br/>Go: API, relay, consumer"]
        NODE -->|SQL| PG[("postgres<br/>source of truth")]
        MIG["migrate<br/>goose, one-shot"] -->|schema| PG
        NODE -->|publish / consume| LEAF["nats leaf<br/>JetStream domain hospital_a"]
        NODE -.->|cached cluster view| PD["pd<br/>metadata, Raft (planned)"]
    end

    subgraph SHARED["shared"]
        HUB["NATS hub cluster"]
    end

    subgraph PEERS["other hospitals"]
        PNODE["node b, node c"]
        PPD["pd b, pd c"]
    end

    LEAF <-->|"leafnode link, mTLS"| HUB
    NODE <-->|"gRPC reads, mTLS (planned)"| PNODE
    PD <-->|"Raft, mTLS (planned)"| PPD
```

## Components

**postgres.** PostgreSQL 16 is each hospital's source of truth. The schema is
managed by goose migrations in `backend/db/migrations`, and Go code accesses it
through sqlc-generated queries on pgx/v5.

**node (Go).** The backend of one hospital. It serves the HTTP API used by
`web`, runs a gRPC server and client for inter-hospital reads, and runs two
background goroutines: the outbox **relay** and the hub **consumer** (Planned).
Today it connects to Postgres and to its local NATS leaf and reports both in
`GET /healthz`.

**web (Vite + React).** The hospital's user interface, a single-page app
served as static files. Today it runs entirely on in-memory mock data
(`web/src/mocks`) behind an async API layer (`web/src/api`), and does not call
the node. Wiring that layer to the node API is Planned.

**gRPC (Planned).** Used for on-demand reads such as `GetPatient` from a
record's home hospital, always with deadlines. If the call fails, the node
falls back to its local replica and marks it stale with `last_synced_at`.
Writes to another hospital's data never use a blocking call. They go through
events or through sagas (workflows).

**PD (Planned).** A metadata service, one per hospital, always a separate
container. PD instances form a Raft cluster (go.etcd.io/raft/v3) that stores
**metadata only**: membership, endpoints, certificate fingerprints, liveness
leases and backup locations. It never stores patient data.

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

**NATS.** Each hospital runs one NATS leaf node with JetStream in its own
domain. All leaves connect to a shared hub over mTLS (one server in dev, a
3-node cluster with R3 streams in production, Planned). The node publishes
only to its local leaf. Hub streams source from every hospital, and each
hospital consumes from the hub with a durable consumer. The full flow, failure
behavior and alternatives are in [nats-architecture.md](nats-architecture.md).

**Security.**

- Private CA, mutual TLS on all inter-hospital traffic: NATS (in place on the
  dev hub links), gRPC, PD and backups (Planned).
- `deploy/pki/pki.sh` (`make certs`) builds the **dev-only** per-node PKI: an
  offline root, one name-constrained intermediate per node, and 30-day
  `grpc`, `nats`, `pd` and `backup` certificates per node.
  `internal/platform/mtls` builds the TLS 1.3 configs from them. No service
  uses them yet; see [pki-and-mtls.md](pki-and-mtls.md#development).
- `deploy/pki/gen-dev-certs.sh` (`make certs-legacy`, run by `make up`) still
  issues the flat-CA certificates for the dev hub and NATS leaves.
- Audit log for cross-hospital reads (Planned).
- Encryption at rest (Planned).

**Backups (Planned).** Per hospital, pgBackRest or WAL-G takes base backups and
archives WAL. Backups are pushed to 1–2 peer hospitals, encrypted with the
owner's key, so peers store them but cannot read them. `deploy/backup/` is
reserved for this and is empty today.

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

1. An API handler writes business data and an `outbox` row in one transaction.
2. The relay publishes outbox rows to the local leaf (`Nats-Msg-Id = event_id`).
3. The leaf stores them in `OUT_<HOSPITAL>`.
4. The hub stream `HOSPITAL_EVENTS` sources from every hospital's stream.
5. Each hospital's consumer applies events through its `inbox` table and acks
   after commit.

Details: [nats-architecture.md § Event flow](nats-architecture.md#3-event-flow-planned).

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

Single-writer ownership is what makes AP safe. Two hospitals never write the
same record, so there are no conflicting versions to merge, only replicas
that are more or less up to date.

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
│   │   │   ├── grpc/          inter-hospital gRPC server and clients
│   │   │   ├── domain/        domain model (patients, events)
│   │   │   ├── store/         transaction helpers around the generated queries
│   │   │   ├── outbox/        relay: outbox rows to the local NATS leaf
│   │   │   ├── inbox/         consumer: hub events applied idempotently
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
│   ├── compose/               docker-compose.yml: hub + 3 hospitals, 19 containers
│   ├── docker/                web Dockerfile (build context web/)
│   ├── nats/                  hub.conf and leaf.conf
│   ├── pki/                   pki.sh (per-node dev PKI), gen-dev-certs.sh (legacy); output in pki/out, gitignored
│   └── backup/                backup tooling (empty)
├── docs/                      this document, nats-architecture.md, adr/000-template.md
└── Makefile                   developer workflow for the whole stack
```

The packages under `internal/node` and `internal/pd` contain only a package
comment today. They fix where each piece will live.

The package for cross-hospital sagas is called `workflow`, not `saga`, to
avoid confusion with the product name.

## Local development

`deploy/compose/docker-compose.yml` models the whole network on one machine:

- **One hub** (`nats-hub`) and **three hospitals** (a, b, c). Each hospital
  has `postgres`, a `nats` leaf, a one-shot `migrate`, `node`, `pd` and `web`.
  That makes 19 containers.
- **One private network per hospital** (`saga-hospital-a`, ...) carrying all
  of that hospital's services.
- **A shared `saga-wan` network** playing the WAN. It carries the hub plus each
  hospital's `nats`, `node` and `pd`, the only services that talk across
  hospitals.

Failures are simulated by changing what is attached to `saga-wan`:

- `make partition H=a` disconnects hospital a's `nats`, `node` and `pd` from
  `saga-wan`. Hospital a keeps serving its web and API from its own network.
- `make heal H=a` reconnects them with their DNS aliases.
- `make hub-stop` and `make hub-start` stop and start the hub container.

Other targets: `make certs`, `make gen` (sqlc and buf through Docker images),
`make build`, `make up` (waits until healthy), `make down`, `make clean`
(also deletes volumes), `make logs [S=service]`, `make status`, `make test`,
`make migrate-new NAME=...`. The README lists host ports.

## Status

| Component | Status | What exists |
|---|---|---|
| Repo layout, Makefile, compose, Dockerfiles | Implemented | 19-container dev stack with healthchecks |
| Dev PKI (legacy flat CA) | Implemented | Certs for the dev hub and NATS leaves, used by `make up` |
| NATS leaf per hospital + dev hub | Implemented | JetStream domains, mTLS leafnode links, 5 s pings |
| NATS hub 3-node cluster (R3) | Planned | — |
| Streams `OUT_<HOSPITAL>`, `HOSPITAL_EVENTS` | Planned | — |
| Postgres + goose migrate | Scaffolded | Runs, no migrations yet |
| sqlc | Scaffolded | Config only, no queries |
| node | Scaffolded | `/healthz` with DB and NATS status |
| Outbox, relay, consumer, inbox | Planned | — |
| gRPC (`GetPatient`, fallback) | Scaffolded | Placeholder `Ping` protos and generated code, no server |
| `internal/platform/mtls` | Implemented | TLS 1.3 configs, revocation hook, `RequireService`, `PeerNodeID`, hot reload; tested |
| mTLS wired into NATS, gRPC, PD, backup agent | Planned | — |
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
| Failure drills (`partition`, `heal`, `hub-stop`, `hub-start`) | Implemented | Makefile targets |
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
