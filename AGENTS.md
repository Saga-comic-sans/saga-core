# saga

saga is a distributed, local-first hospital management system. Each hospital runs its own stack (Go node, web app, PostgreSQL,
NATS, PD) and exchanges data with the other hospitals over mTLS. Product requirements: `PRD.md` in the parent `Devfest26` repo.
System design: [architecture](docs/architecture.md). Design system: [web/DESIGN.md](web/DESIGN.md).

This file is an index. Rules live in [guides/](guides/README.md) and are enforced by checkers, git hooks, CI and Claude Code hooks.
**If two rules conflict, or a rule is unclear: stop and ask the owner (the repo maintainer).**

## Non-negotiables

1. Stay inside the issue's scope; nothing from out of scope. [scope-and-issues](guides/general/scope-and-issues.md)
2. Read the guides of the area you touch before editing. [guides/README](guides/README.md)
3. The HTTP contract is `backend/api/openapi.yaml`: change it first, regenerate, then every consumer. [contracts](guides/contracts.md)
4. New web features come from `make new-feature NAME=<name>`; no new files in the legacy flat web folders. [feature-modules](guides/frontend/feature-modules.md)
5. The stack is fixed: nothing new in `web/package.json` or `backend/go.mod` without the owner. [principles](guides/general/principles.md)
6. Hospitals stay local-first: single-writer ownership, outbox/inbox events, never block on the hub or PD. [domain-rules](guides/general/domain-rules.md)
7. Secrets: never read or write `.env` / `.env.*` (only `.env.example`); never copy `deploy/pki/out`; no real patient data anywhere. [security](guides/backend/security.md)
8. Never edit protected or generated files, never disable a lint rule or check to get green. [quality-gates](guides/general/quality-gates.md)
9. `make check` passes before you report done, and the report is honest. [definition-of-done](guides/general/definition-of-done.md)
10. Branch `feat/<issue>-<slug>`, Conventional Commits, PR to `master` with `Refs #<n>`; no Co-Authored-By or "generated with" lines; never commit or push unless asked. [git-and-commits](guides/general/git-and-commits.md)

## Repo map

| Path | What | Entry point |
| --- | --- | --- |
| `backend` | Go module: node, pd, platform kit, sqlc, goose, proto, OpenAPI spec | [backend/AGENTS.md](backend/AGENTS.md) |
| `web` | Vite + React + TanStack Router and Query app | [web/AGENTS.md](web/AGENTS.md) |
| `deploy` | compose stack, Dockerfiles, NATS configs, dev PKI, backups | [docs/architecture.md](docs/architecture.md) |
| `docs` | architecture, ADRs, networking | [docs/architecture.md](docs/architecture.md) |
| `guides` | the rules (single source of truth) | [guides/README.md](guides/README.md) |

## Commands

| Command | Does |
| --- | --- |
| `make check` | the one gate: `check-ai`, `check-arch`, `fmt-check`, `test`, `web-check` |
| `make check-arch` | web and backend architecture checkers |
| `make new-feature NAME=<name>` | create a web feature |
| `make gen` / `make gen-openapi` / `make gen-openapi-ts` | sqlc + protobuf / Go models / web types |
| `make hooks` | enable the git hooks for this clone |
| `make up` / `make down` | run the full dev stack |

## AI tooling

- Skills: project — `engineering-guides`, `implement-issue`, `review-issue`, `review-pr`, `saga-domain`, `saga-ui`, `typescript-code`, `react-code`, `tanstack-query`, `contracts`, `go-service`, `sqlc-goose`, `nats-outbox`; community (vendored, pinned in `skills-lock.json`, the guides win) — `accessibility`, `api-and-interface-design`, `frontend-design`, `golang-code-style`, `golang-concurrency`, `golang-context`, `golang-continuous-integration`, `golang-database`, `golang-error-handling`, `golang-grpc`, `golang-lint`, `golang-naming`, `golang-project-layout`, `golang-security`, `golang-stretchr-testify`, `golang-structs-interfaces`, `golang-testing`, `msw`, `playwright-best-practices`, `security-and-hardening`, `supabase-postgres-best-practices`, `tailwind-design-system`, `tanstack-query-best-practices`, `tanstack-router`, `typescript-advanced-types`, `vercel-composition-patterns`, `vercel-react-best-practices`, `vitest`, `web-design-guidelines`, `zod`
- Agents: `spec-guardian`, `architecture-guardian`, `backend-guardian`, `ui-guardian`, `state-architect`
- Commands: `check`, `new-feature`, `new-endpoint`, `implement-ticket`, `review-pr`
- MCP: `context7` (library docs)
