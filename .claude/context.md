# saga: read before coding

Distributed, local-first hospital system. `backend/` is Go (node, pd, PostgreSQL via sqlc + goose, NATS, gRPC). `web/` is Vite + React + TanStack Router and Query. The HTTP contract is spec-first: `backend/api/openapi.yaml`.
Start at `AGENTS.md`, then the `AGENTS.md` of the area you touch. Rules live in `guides/` (index `guides/README.md`); hooks, checkers, git hooks and CI enforce them.

- Stay inside the issue scope; anything unclear: stop and ask the owner.
- New web code goes in `web/src/features/<feature>` (generator: `make new-feature NAME=<name>`), never in the legacy flat folders.
- The stack is fixed: nothing new in `web/package.json` or `backend/go.mod` without asking.
- UI follows `web/DESIGN.md`. Business rules come from `PRD.md` and `docs/`.
- Never edit protected or generated files, never disable a check to get green. Before finishing: `make check`, report honestly.
- Never commit or push unless asked; no Co-Authored-By or "generated with" lines.
