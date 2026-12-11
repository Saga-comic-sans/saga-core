# Backend architecture

`backend/` is one Go module (`github.com/hikiuzrx/saga`) with two binaries: `cmd/node` (one per hospital: HTTP API, gRPC, outbox
relay, consumer) and `cmd/pd` (metadata service). The system design is in [architecture](../../docs/architecture.md) and
[nats-architecture](../../docs/nats-architecture.md); **Planned** parts there are not built. If the compose scaffold and
`docs/nats-architecture.md` disagree on the NATS topology, the doc is the target; ask the owner before building either.
Rules marked **checked** fail `make check-arch`.

## 1. Folder map

```
backend/
├── cmd/{node,pd}/             binaries: wire config, log, DB, NATS, servers. No business rules.
├── internal/node/
│   ├── api/                   HTTP handlers; `api/gen` is generated from openapi.yaml
│   ├── grpc/                  gRPC server and client
│   ├── domain/                the hospital model and rules; declares the interfaces it needs
│   ├── store/                 implements domain interfaces on PostgreSQL through sqlc
│   ├── outbox/, inbox/        relay of committed rows to NATS; idempotent consumption
│   └── workflow/              workflow runs and sagas
├── internal/pd/{api,fsm,raftnode,transport}/
├── internal/platform/{config,log,mtls,hlc,ids}/   shared kit, imports neither node nor pd
├── internal/database/{queries,sqlc}/              SQL and generated code
├── pkg/{env,json,uuid}/       small public utilities
├── db/migrations/             goose migrations (also sqlc's schema source)
├── proto/, gen/               protobuf sources and generated code
├── events/v1/                 event JSON schemas
└── test/{integration,chaos}/
```

## 2. Dependency rules (checked)

| From → To | Allowed? |
| --- | --- |
| `internal/node/*` → `internal/platform`, `pkg` | yes |
| `internal/node` ↔ `internal/pd` | **no**, either direction |
| `internal/platform`, `pkg` → `internal/node`, `internal/pd` | **no** |
| `domain` → `net/http`, `google.golang.org/grpc`, `github.com/jackc/pgx`, `internal/database/sqlc`, `nats-io` | **no**: declare an interface, `store` implements it |
| `api`, `grpc` → `domain` | yes |
| `api`, `grpc` → `store`, `internal/database/sqlc` | **no**: go through `domain` |
| `fmt.Print*`, `log.Print*`, `println` outside `cmd/` and tests | **no**: use `internal/platform/log` |
| `package` name differs from the directory name (or `<dir>_test`) | **no** |

Generated code (`gen/`, `internal/database/sqlc/`, `internal/node/api/gen/`) is excluded from the checks and never edited.

## 3. Rules

- A write is one transaction: business rows, an `audit_events` row and, when other hospitals must know, an `outbox` row.
- `context.Context` is the first parameter of every function that does I/O; deadlines on every gRPC call; the app never blocks on the hub or PD.
- Single-writer ownership: only the home hospital writes a record; replicas are read-only with a last-synced time ([domain-rules](../general/domain-rules.md)).
- A handler decodes, calls `domain`, maps the result; no SQL and no rules in handlers.

Related: [http-api](http-api.md), [database](database.md), [errors](errors.md), [naming-and-style](naming-and-style.md).
Community depth: skills `golang-project-layout`, `golang-structs-interfaces`, `golang-concurrency`, `golang-context`.
