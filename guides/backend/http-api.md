# HTTP API

The node serves the web app on `/api/v1` (nginx proxies `/api/` on the same origin); `/healthz` is outside the prefix.
The conventions below come from the node API document [docs/api.md](../../docs/api.md); where they differ, `docs/api.md` and the spec win.
The spec is [contracts](../contracts.md): handlers use the models generated into `backend/internal/node/api/gen/` (and the server interface once enabled).

- **JSON** camelCase; ids are UUID strings (UUIDv7 made by the node); dates ISO 8601.
- **Auth**: an HTTP-only session cookie from sign-in; patient-record endpoints also need a session that passed the second factor.
- **Errors**: `{ "error": "<code>", "message": "<text>" }` plus `fields` on 422. Statuses: 400 `invalid`, 401 `unauthenticated`,
  403 `forbidden` or `second_factor_required`, 404 `not_found`, 409 `conflict`, 422 `validation` ([errors](errors.md)).
- **Concurrency**: mutable rows carry `version`; `PATCH`/`PUT` may send `If-Match: <version>` and get 409 on mismatch.
- **Lists**: `page`, `pageSize` (default 10, max 100) where paginated.
- **Writes** follow [architecture](architecture.md) section 3: one transaction, audit row, outbox row when needed.
- One Go package per module under `internal/node/api/<module>`, its queries in `internal/database/queries/<module>.sql`.

Related: [database](database.md), [security](security.md). Community depth: skill `api-and-interface-design`.
