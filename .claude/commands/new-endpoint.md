---
description: Add an HTTP endpoint the spec-first way (OpenAPI, then Go, then web)
---

For `$ARGUMENTS` (for example `GET /patients/{id}`), follow skill `contracts` in this order:

1. Edit `backend/api/openapi.yaml` (operation, request, response, every error status).
2. `make gen-openapi` and `make gen-openapi-ts`.
3. Write the failing test, then the handler in `backend/internal/node/api/<module>` (skill `go-service`), query in `backend/internal/database/queries/<module>.sql` then `make gen` (skill `sqlc-goose`).
4. Web: the feature's `api/service.ts`, `api/mappers.ts`, `api/queries.ts`.
5. `make check`.
