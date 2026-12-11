# saga

Distributed, local-first hospital management system. Each hospital runs its own
stack (Go node, Vite + React web, PostgreSQL, NATS JetStream, PD). Nodes talk
directly to each other over mTLS: live reads over gRPC, targeted sends over
NATS JetStream. No node stores another node's records. See
[docs/nats-architecture.md](docs/nats-architecture.md).

> **Dev stack note.** The compose stack still links hospitals through a shared
> NATS hub with leaf nodes. That is the suggested alternative design and will
> be replaced by standalone NATS servers linked directly.

> **Status: scaffolding.** Containers, networking, PKI and tooling are in
> place. Business logic (outbox/inbox, consumers, gRPC services, Raft) comes
> in later tasks. See [docs/architecture.md](docs/architecture.md).

## Prerequisites

- Docker with Compose v2 (Docker Desktop, colima, ...). The full stack is 19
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
make up      # build and start hub + hospitals a, b, c; waits until healthy
make status  # each node's /healthz
```

Then open http://localhost:3001, :3002 and :3003 (one web console per hospital).

Hub leaf connections: `curl -s localhost:8222/leafz`.

## Makefile targets

| Target | Description |
|--------|-------------|
| `make gen` | Generate sqlc (`backend/internal/database/sqlc`) and protobuf/gRPC (`backend/gen/`) code |
| `make certs` | Dev-only per-node PKI: root, an intermediate for each node in `NODES` (default `node-a node-b node-c`), service certs |
| `make certs-node NODE=node-d` | Admit one more node and issue its certs |
| `make certs-renew` / `make certs-list` / `make certs-clean` | Reissue service certs / show expiries / delete `deploy/pki/out` |
| `make certs-legacy` | Old flat dev CA for the current hub-and-leaf NATS stack (run by `make up`) |
| `make build` | `go build ./...` in `backend/` and build all Docker images |
| `make up` / `make down` | Start (and wait for healthy) / stop the stack, keeping volumes |
| `make clean` | Stop and **delete all volumes** |
| `make logs [S=node-a]` | Follow logs, optionally for one service |
| `make status` | `curl` each node's `/healthz` |
| `make test` | `go vet ./...` and `go test ./...` in `backend/` |
| `make partition H=a` / `make heal H=a` | Disconnect / reconnect hospital a's nats, node and pd from the `saga-wan` network |
| `make hub-stop` / `make hub-start` | Stop / start the shared NATS hub |
| `make migrate-new NAME=create_x` | New goose SQL migration in `backend/db/migrations/` |

## Ports (host)

| Service | hospital a | hospital b | hospital c |
|---------|-----------:|-----------:|-----------:|
| web | 3001 | 3002 | 3003 |
| node HTTP | 8081 | 8082 | 8083 |
| pd HTTP | 7081 | 7082 | 7083 |
| postgres | 5441 | 5442 | 5443 |
| nats client | 4231 | 4232 | 4233 |
| nats monitoring | 8231 | 8232 | 8233 |

NATS hub monitoring: **8222**. The hub's client (4222) and leafnode (7422)
ports are only reachable on the `saga-wan` network.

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
