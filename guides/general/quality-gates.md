# Quality gates

## The one gate

`make check` runs, in order:

| Step | What it enforces |
| --- | --- |
| `check-ai` | guides, `AGENTS.md`/`CLAUDE.md`, skills, agents, commands, hooks, lock file and forbidden terms agree |
| `check-arch` | `web/scripts/check-architecture.mjs` and `backend/scripts/check-architecture.mjs` |
| `fmt-check` | `gofmt -l backend` prints nothing |
| `test` | `go vet ./...` and `go test ./...` in `backend/` |
| `web-check` | `tsc --noEmit` and `vite build` in `web/` |

CI (`.github/workflows/ci.yml`, `web.yml`) runs the same steps. `.githooks/pre-commit` runs the fast part (secret scan, `check-ai`,
`check-arch`, `fmt-check`).

## Never

- Disable a lint rule, a checker rule, a test or a hook to get green.
- Edit generated or protected files (list: `.claude/hooks/protected.mjs`).
- Mark a test skipped or focused in a PR.

Not yet in the gate (proposed as issues): Prettier, a web linter, a web test runner, `golangci-lint`.
