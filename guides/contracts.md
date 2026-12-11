# Contracts

`backend/api/openapi.yaml` is the contract between the Go node and the web app. It is the source; code is generated from it.
It is derived from the endpoint tables of the node API document [docs/api.md](../docs/api.md), and from `web/src/mocks/types.ts` for shapes.

## Flow (one change, one branch, all of these together)

1. Edit `backend/api/openapi.yaml` (path, operation id, request, response, errors).
2. `make gen-openapi`: Go models into `backend/internal/node/api/gen/` (protected, generated). The strict server interface also needs the `oapi-codegen` runtime module in `go.mod`; the first handler issue asks the owner for it and then turns `generate.strict-server` on in `backend/api/oapi-codegen.yaml`.
3. `make gen-openapi-ts`: TypeScript types into `web/src/shared/api/schema.gen.ts` (protected, generated).
4. Implement the handler to match the spec (the generated models, and the generated server interface once enabled) ([http-api](backend/http-api.md)); tests first.
5. Web: the feature's `api/service.ts` takes its types from the schema; `api/mappers.ts` turns them into UI types
   ([data-layer](frontend/data-layer.md)); update the mocks that stand in for the endpoint.
6. `make check`.

## Rules

- Ids are UUID strings; JSON is camelCase; dates are ISO 8601 strings; durations carry their unit in the name.
- Errors use one envelope `{ "error": "<code>", "message": "<text>", "fields"?: {…} }` ([errors](backend/errors.md)).
- A released field is never changed silently: add a field (deprecate the old) or a new path version.
- A shape the spec cannot express is a question for the owner, not a hand-written type.

Related: [http-api](backend/http-api.md), [data-layer](frontend/data-layer.md). Community depth: skill `api-and-interface-design`.
