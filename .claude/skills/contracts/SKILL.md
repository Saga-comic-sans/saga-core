---
name: contracts
description: Add or change an HTTP shape the spec-first way: edit backend/api/openapi.yaml, regenerate Go and TypeScript, update every consumer in the same change. Use when a request or response shape changes or a new endpoint is added.
---

# Changing the contract

Full rules: [contracts](../../../guides/contracts.md).

One change, one branch, all of these together:

1. Edit `backend/api/openapi.yaml`: path, operation id, request, response and every error status with the shared `Error` schema.
2. `make gen-openapi` (Go models) and `make gen-openapi-ts` (`web/src/shared/api/schema.gen.ts`). Both outputs are generated and protected; never edit them.
3. Backend: implement the handler to match the spec; test each documented status.
4. Web: `api/service.ts` takes its types from the schema, `api/mappers.ts` maps them to UI types, the mock that stood in for the endpoint is replaced or updated.
5. `make check`.

A released field is never changed silently: add a field or a new path version.

Community depth: `api-and-interface-design`.
