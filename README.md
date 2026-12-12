# saga

Distributed, local-first hospital management system. Each hospital runs its own
stack (Go node, Vite + React web, PostgreSQL, NATS JetStream, PD). Nodes talk
directly to each other over mTLS: live reads over gRPC, targeted sends over
NATS JetStream. No node stores another node's records. See
[docs/nats-architecture.md](docs/nats-architecture.md).

> **Status: scaffolding.** Containers, networking, PKI and tooling are in
> place. Business logic (outbox/inbox, consumers, gRPC services, Raft) comes
> in later tasks. See [docs/architecture.md](docs/architecture.md).

## Prerequisites

- Docker with Compose v2 (Docker Desktop, colima, ...). The full stack is 22
  containers; give the VM at least 4 CPUs / 8 GB (e.g. `colima start --cpu 4 --memory 8`).
- Go 1.27+
- Node.js 22+ and pnpm (only to work on `web/` outside Docker)
- `openssl` and `make`

sqlc and buf run from pinned Docker images, and goose is built into the
migrate image: nothing else to install.

## Quickstart

```sh
make certs   # DEV-ONLY per-node PKI (root, node-a/b/c intermediates, service certs) into deploy/pki/out/
make gen     # sqlc + buf code generation
make up      # build and start nodes a, b, c (NATS linked directly); waits until healthy
make status  # each node's /healthz
```

Then open http://localhost:3001, :3002 and :3003 (one web console per hospital).

Each node's `/healthz` shows its NATS, its `OUT_` stream and every peer (reachable, pending messages).

Federated learning: each node starts the `saga/trainer:dev` image (built locally, never pulled or started by `up`) once per training job, through its own `docker-proxy-<h>` socket proxy that allows container operations only and sits on the hospital network alone ([docs/federated-learning.md](docs/federated-learning.md)).

Membership comes from PD, not from a static peer list: pd-a bootstraps, pd-b and pd-c join through seeds, and each backend watches its local PD, caches the member list on disk and creates its consumers, peer connections and NATS peer permissions from it. `/healthz` shows where the list came from (`cluster.source`: `pd` or `cache`).

## Makefile targets

| Target | Description |
|--------|-------------|
| `make gen` | Generate sqlc (`backend/internal/database/sqlc`) and protobuf/gRPC (`backend/gen/`) code |
| `make certs` | Dev-only per-node PKI: root, an intermediate for each node in `NODES` (default `node-a node-b node-c`), service certs |
| `make certs-node NODE=node-d` | Admit one more node and issue its certs |
| `make certs-renew` / `make certs-list` / `make certs-clean` | Reissue service certs / show expiries / delete `deploy/pki/out` |
| `make certs-test` | Test `deploy/pki/pki.sh` in temporary directories: two-machine admission, key locations, refusals, dev targets |

The `certs*` targets are the dev shortcut: node and offline sides run on one machine. For real nodes, follow the
production admission runbook in [docs/pki-and-mtls.md](docs/pki-and-mtls.md#production-admission-runbook)
(`pki.sh node-csr`, `sign-node`, `node-install`, `issue` on separate machines).
| `make build` | `go build ./...` in `backend/` and build all Docker images, the trainer image included |
| `make up` / `make down` | Build the trainer image, start (and wait for healthy) / stop the stack, keeping volumes |
| `make trainer-build` | Build the federated-learning trainer image `saga/trainer:dev` from `trainer/` |
| `make trainer-test` | Run the trainer's pytest suite in a Python container |
| `make trainer-sim` | Generate the synthetic FL data (`backend/internal/node/seed/fl/*.csv`) and simulate a federated run |
| `make clean` | Stop and **delete all volumes** |
| `make logs [S=node-a]` | Follow logs, optionally for one service |
| `make status` | `curl` each node's `/healthz` |
| `make test` | `go vet ./...` and `go test ./...` in `backend/` |
| `make partition H=a` / `make heal H=a` | Disconnect / reconnect node a's nats and node from all its pair networks |
| `make cut A=a B=b` / `make link A=a B=b` | Cut / restore the link between two nodes (`saga-wan-ab`: nats, node and pd) |
| `make pd-status` | Each PD's Raft status (role, leader, term, indexes, peers) |
| `make pd-kill-leader` / `make pd-restart NODE=a` | Kill the current PD leader / restart one PD |
| `make migrate-new NAME=create_x` | New goose SQL migration in `backend/db/migrations/` |

## Ports (host)

| Service | hospital a | hospital b | hospital c |
|---------|-----------:|-----------:|-----------:|
| web | 3001 | 3002 | 3003 |
| node HTTP | 8081 | 8082 | 8083 |
| pd HTTP | 7081 | 7082 | 7083 |
| pd gRPC (mTLS) | 7001 | 7002 | 7003 |
| postgres | 5441 | 5442 | 5443 |
| nats client | 4231 | 4232 | 4233 |
| nats monitoring | 8231 | 8232 | 8233 |

NATS client ports require TLS 1.3 and a client certificate from the dev PKI.
Mesh tests against the running stack: `cd backend && go test -tags chaos -count=1 ./test/chaos/`.

Postgres credentials (dev): `saga` / `saga`, database `saga`.

## AI environment

Claude Code works under guardrails: rules in [guides/](guides/README.md) (index [AGENTS.md](AGENTS.md)), hooks in `.claude/`, architecture checkers, git hooks (`make hooks` once per clone) and one gate, `make check`. See [guides/general/ai-workflow.md](guides/general/ai-workflow.md).

## Layout

```
backend/                         everything Go (one module: github.com/hikiuzrx/saga)
  cmd/{node,pd}                  binaries
  internal/node/...              node packages (api, grpc, domain, store, outbox, inbox, workflow)
  internal/pd/...                pd packages (raftnode, transport, fsm, api)
  internal/platform/...          config, log, mtls, hlc, ids
  internal/database/             sqlc queries + generated code
  pkg/{env,uuid,json}            small shared utilities
  db/migrations                  goose migrations (also sqlc's schema source)
  proto/, gen/                   protobuf sources and generated Go/gRPC code
  events/v1                      event JSON schemas
  test/{integration,chaos}       tests
  docker/                        Dockerfiles: node, pd, migrate (build context backend/)
  go.mod, sqlc.yaml, buf.yaml    module and codegen config
web/                             Vite + React app on mock data
deploy/                          compose, web Dockerfile, NATS configs, dev PKI, backup
docs/                            architecture and ADRs
Makefile                         entry point for the whole stack (run from the repo root)
```

To work on the Go code directly, `cd backend` first (`go build ./...`, `go test ./...`).
Make targets can be run from the repo root.
