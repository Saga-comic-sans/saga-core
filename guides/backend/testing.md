# Backend testing

| Kind | Where | Run |
| --- | --- | --- |
| unit (domain rules, mappers, small helpers) | `*_test.go` next to the code | `make test` |
| integration (store against PostgreSQL, API flows) | `backend/test/integration` | with the compose database up |
| chaos (partition, hub down, restart) | `backend/test/chaos` | `make partition H=a`, `make heal H=a` |

- Table-driven tests with named cases; `t.Parallel()` where safe; `-race` for concurrent code.
- `domain` is tested without a database through fakes of its interfaces.
- Time, ids and clocks are injected so tests are deterministic (`internal/platform/hlc`, `internal/platform/ids`).
- A bug fix starts with a failing test. Every endpoint has a test for each documented error status.
- Fixtures are synthetic; never real patient data.

Related: [architecture](architecture.md). Community depth: skills `golang-testing`, `golang-stretchr-testify`.
