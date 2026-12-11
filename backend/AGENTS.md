# backend: SAGA node and PD (Go)

One Go module, `github.com/hikiuzrx/saga`. `cmd/node` is the hospital backend (HTTP API, gRPC, outbox relay, consumer);
`cmd/pd` is the metadata service. PostgreSQL through sqlc and goose, NATS JetStream between hospitals, mTLS everywhere.
System design: [architecture](../docs/architecture.md), [nats-architecture](../docs/nats-architecture.md). Parts marked Planned there are not built.

## Shape

`internal/node/{api,grpc,domain,store,outbox,inbox,workflow}` · `internal/pd/*` · `internal/platform/*` (shared kit) ·
`internal/database/{queries,sqlc}` · `db/migrations` · `proto`, `gen` · `events/v1` · `api/openapi.yaml` (the HTTP contract) · `test/{integration,chaos}`.

## Must follow

- [architecture](../guides/backend/architecture.md) · [http-api](../guides/backend/http-api.md) · [database](../guides/backend/database.md) · [errors](../guides/backend/errors.md)
- [security](../guides/backend/security.md) · [config-env](../guides/backend/config-env.md) · [testing](../guides/backend/testing.md) · [naming-and-style](../guides/backend/naming-and-style.md)
- [contracts](../guides/contracts.md): the OpenAPI spec comes first.

## Commands (from the repo root)

`make test` · `make fmt-check` · `make check-arch` · `make gen` (sqlc + buf) · `make gen-openapi` · `make migrate-new NAME=<name>` · `make up` / `make down`
