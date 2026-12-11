# Definition of done

An issue is done when all of these hold:

1. Every acceptance criterion of the issue is met and covered by a test (Go: `go test`; web: the test runner once it exists).
2. Nothing outside the issue's scope changed.
3. `make check` passes locally and in CI.
4. New web features were created with `make new-feature`; the architecture checkers pass.
5. A request or response change is in `backend/api/openapi.yaml` first, the generated code is refreshed, and every consumer
   (handler, `service.ts`, `mappers.ts`, mocks) is updated ([contracts](../contracts.md)).
6. UI follows `web/DESIGN.md`; every data view has loading, empty and error states; copy exists in all three catalogues
   ([i18n](../frontend/i18n.md)).
7. Migrations are new files created with `make migrate-new`; sqlc output is regenerated with `make gen`.
8. The PR says how it was tested; the guardian agents have no open findings.
