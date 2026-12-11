---
name: go-service
description: The saga Go service shape: layers (api, domain, store), declared-by-consumer interfaces, errors mapped once, context everywhere, logging through platform/log. Use when adding or changing Go code in backend/.
---

# Go service (short form)

Full rules: [architecture](../../../guides/backend/architecture.md), [errors](../../../guides/backend/errors.md), [http-api](../../../guides/backend/http-api.md), [naming-and-style](../../../guides/backend/naming-and-style.md).

- Layers: `api` (decode, call `domain`, map result) → `domain` (rules; declares the interfaces it needs) → `store` (implements them with sqlc). `api` and `grpc` never import `store` or sqlc; `domain` imports no `net/http`, grpc, pgx or NATS. `node` and `pd` never import each other.
- `context.Context` first; deadlines on every gRPC call; never block on the hub or PD.
- Errors: wrap with `%w`; sentinel domain errors; one place maps them to HTTP statuses and the error envelope.
- Logging only through `internal/platform/log`; no `fmt.Print*` outside `cmd/`.
- A write is one transaction: business rows, an `audit_events` row, an `outbox` row when other hospitals must know.
- Tests first; table-driven; `domain` tested through fakes. `make check-arch` and `make test` before anything else.

Community depth: `golang-project-layout`, `golang-structs-interfaces`, `golang-error-handling`, `golang-context`, `golang-concurrency`, `golang-testing`.
