# saga architecture

saga is a distributed hospital management system. **Every hospital is a
standalone, local-first stack** that keeps working with no WAN at all; hospitals
share data asynchronously through a NATS hub and read from each other on demand
over gRPC. All traffic between hospitals uses mutual TLS.

> Status: scaffolding. The containers, networks, PKI and tooling exist; the
> outbox/inbox pipeline, consumers, gRPC services and Raft are later tasks.

## Topology

```
                         ┌───────────────────────────────┐
                         │          NATS hub             │
                         │  JetStream domain "hub"       │
                         │  leafnode listener :7422 mTLS │
                         └──────▲─────────▲─────────▲────┘
                    saga-wan    │ mTLS    │ mTLS    │ mTLS
          ┌─────────────────────┘         │         └────────────────────┐
          │                               │                              │
┌─────────┴──────────────┐ ┌──────────────┴─────────┐ ┌──────────────────┴─────┐
│ hospital a             │ │ hospital b             │ │ hospital c             │
│ (saga-hospital-a net)  │ │ (saga-hospital-b net)  │ │ (saga-hospital-c net)  │
│                        │ │                        │ │                        │
│  web-a ──► node-a ◄─┐  │ │  web-b ──► node-b      │ │  web-c ──► node-c      │
│             │   │   │  │ │             │   │      │ │             │   │      │
│     postgres-a  │   │  │ │     postgres-b  │      │ │     postgres-c  │      │
│                 ▼   │  │ │                 ▼      │ │                 ▼      │
│   nats-a (leaf,     │  │ │   nats-b (leaf,        │ │   nats-c (leaf,        │
│   domain hospital_a)│  │ │   domain hospital_b)   │ │   domain hospital_c)   │
│                     │  │ │                        │ │                        │
│   pd-a ─────────────┘  │ │   pd-b                 │ │   pd-c                 │
│   migrate-a (one-shot) │ │   migrate-b (one-shot) │ │   migrate-c (one-shot) │
└────────────────────────┘ └────────────────────────┘ └────────────────────────┘
   node, pd and nats leaf of each hospital are also attached to saga-wan
   (node↔node gRPC and pd↔pd Raft will use it, both over mTLS)
```

## Components (per hospital)

| Component  | Role |
|------------|------|
| `node`     | Go backend. Owns the hospital's Postgres, exposes the HTTP API to `web`, and (later) runs the outbox relay and the hub consumer. |
| `postgres` | PostgreSQL 16, schema managed by goose migrations, queries via sqlc (pgx/v5). |
| `nats` leaf| NATS server with JetStream in its own domain (`hospital_<h>`). The node only ever talks to its local leaf; the leaf ↔ hub link does store-and-forward when the WAN is down. |
| `pd`       | Placement driver: future Raft (go.etcd.io/raft/v3) store for **cluster metadata only** (membership, endpoints, cert fingerprints, leases, backup locations). Always a separate container. |
| `web`      | Next.js console for that hospital; calls its own node server-side. |
| `migrate`  | One-shot goose container; runs migrations and exits before `node` starts. |

## Design rules

- **Local-first.** A hospital never blocks on the hub or on PD. With the WAN cut,
  it keeps serving reads and writes from local data.
- **Single writer per record.** Each record has a `home_hospital_id`; only the
  home hospital writes it, others keep read-only replicas. There is no
  cross-hospital consensus for patient data.
- **UUIDv7 ids** everywhere (`pkg/uuid`; sqlc maps `uuid` to `google/uuid.UUID`).
- **Transactional outbox.** A business write and its outbox row commit in the
  same transaction; API handlers never publish to NATS directly.
- **Idempotent inbox.** Consumers record each `event_id` in an inbox table,
  apply only newer versions to replicas, and ack after commit.
- **mTLS on every inter-hospital link** (leaf ↔ hub today; gRPC and PD Raft later).

## NATS

- Hub: JetStream domain `hub`; leafnode listener requires a client cert
  signed by the saga CA (`verify: true`).
- Leaves: one config (`deploy/nats/leaf.conf`) parameterised by env
  (`NATS_SERVER_NAME`, `JS_DOMAIN`, `HUB_LEAF_URL`). Distinct domains keep each
  hospital's JetStream API (`$JS.hospital_a.API.>`) separate from the hub's
  (`$JS.hub.API.>`), so local JetStream works with the hub unreachable.
- No streams are defined yet.
- **Production:** run the hub as a 3-node cluster (`cluster {}` block with
  routes, all with `server_name`s, same `domain: hub`) and use R3 streams;
  leaves list all three hub URLs in their remote.

## Networks and failure drills

- `saga-hospital-<h>`: private bridge for one hospital.
- `saga-wan`: shared network for the hub and each hospital's nats/node/pd.
- `make partition H=a` disconnects hospital a's nats, node and pd from
  `saga-wan`; `make heal H=a` reconnects them (with their DNS aliases).
- `make hub-stop` / `make hub-start` simulate a hub outage.

## PKI

`deploy/pki/gen-dev-certs.sh` (DEV ONLY) issues a CA plus one cert per
service (`nats-hub`, and `node-<h>`, `pd-<h>`, `nats-<h>` for each hospital).
Every cert has serverAuth + clientAuth and SANs `<name>`, `saga-<name>`,
`localhost`, `127.0.0.1`.
