# AI environment for saga-core (stage A)

Status: proposed, awaiting owner approval. Not committed.

## Intent

saga-core is a monorepo with a Go backend (`backend/`) and a Vite + TanStack Router + TanStack Query web app (`web/`).
The owner wants an AI agent (Claude Code) to work in it inside a strict, guided environment, the way the owner's reference repo
does: one place for rules, hooks that block dangerous or forbidden actions, checkers that fail on architecture violations,
generators that create structure, reviewer agents, and a pinned set of popular community skills.

Why: the agent has to follow the repo's architecture without being re-told each session, and a mistake (editing a generated
file, reading `.env`, skipping a check, adding a dependency) has to be stopped mechanically, not by hope.

Reference implementation read in full: the owner's reference repo (`AGENTS.md`, `guides/`, `.claude/`, `.opencode/`, `.githooks/`,
`.github/`, `.intent/`, `scripts/check-ai-environment.mjs`, `apps/web/scripts/*`, `skills-lock.json`).

## Scope of the whole effort

- **Stage A (this document):** the AI environment. Docs, rules, hooks, checkers, generator, guardians, commands, skills, git
  hooks, CI, the Makefile gate, and the OpenAPI contract pipeline (tooling and rules, not the endpoint content).
- **Stage B (not in this document):** the web refactor to feature folders with a TanStack Query layer on a real API client,
  and the Go HTTP handler skeleton. The owner will create these as separate GitHub issues. They are built under the stage A
  guardrails.

## Goals

1. Rules live in `guides/`; `AGENTS.md` files are thin indexes; `CLAUDE.md` is `@AGENTS.md`.
2. Hooks stop forbidden edits and commands before they happen, and run formatters and checkers after each edit.
3. `make check` is the one gate: AI-environment check, architecture checks, Go vet and tests, web typecheck and build.
4. A web feature generator and a web architecture checker encode the feature-based architecture (same shape as the reference repo:
   `features/<f>/{api/{keys,service,mappers,queries,mutations},components,hooks,stores,lib,types,index.ts}`).
5. Go and web architecture is written down as target rules, with a ratchet so the legacy flat web code can shrink issue by issue.
6. Contract is spec-first: `backend/api/openapi.yaml` is the source; Go server stubs and TypeScript types are generated from it.
7. Popular community skills for Go and for the web stack are vendored, pinned by commit, and protected from hand edits.

## Non-goals

- The web refactor itself, and any endpoint, handler or business logic (stage B and later issues).
- The OpenAPI endpoint content. It derives from `docs/api.md` on the unmerged branch `origin/feat/api-contract`, and from the
  web `src/mocks/types.ts`. A stage B issue writes it.
- OpenCode mirroring (`.opencode/`), Copilot-specific tooling beyond `.github/copilot-instructions.md`, mobile guides and skills.
- Adding web dependencies (Prettier, oxlint, Vitest, `openapi-fetch`). Each needs the owner's yes and is proposed as a stage B issue.
- `golangci-lint` adoption (not installed on the owner's machine). A follow-up issue.

## Anti-goals (would make this a failure even if it technically works)

- Rules that contradict the existing code or `web/DESIGN.md` so the agent is blocked from normal work on day one.
- A checker or hook the agent can edit to get green. All guardrails are protected files.
- A second copy of a rule. A rule is written once in `guides/`; skills and `AGENTS.md` link to it.
- Vendored third-party text treated as authority over the guides.

## Constraints

- No new entries in `web/package.json` or `backend/go.mod` in stage A. Hooks, checkers and the generator are zero-dependency
  Node `.mjs` scripts (Node 22 is installed). Go tools run via `go run <pkg>@<version>` or pinned Docker images.
- No commits, pushes or PRs by the agent unless the owner asks in that session. The work is left as uncommitted changes
  on a branch `chore/ai-environment` created from `master`.
- Default branch is `master` (not `develop`). Work branches `feat/<issue>-<slug>`, PR to `master`.
- Existing files kept and extended: `web/AGENTS.md`, `web/DESIGN.md`, `.github/workflows/web.yml`, `Makefile`, `README.md`.
- Third-party skills are fetched from GitHub with `git clone --depth 1` into a scratch directory, scanned for load-time shell
  commands and downloads, then copied with their LICENSE; never fetched through a package runner.

## Approaches considered

1. **Faithful port of the reference repo, minus mobile and OpenCode, built in two stages.** Full mechanism: guides, hooks, checkers,
   generator, guardians, skills, git hooks, CI. Chosen.
2. **Lean core:** `AGENTS.md`, guides, hooks, one checker. No generator, no guardians. Faster, but the architecture is advice
   only, which is the thing the owner wants to avoid.
3. **Everything in one pass, including the web refactor.** Rejected: the environment cannot enforce its own refactor until it
   exists, and the owner wants the refactor as separate issues.

The owner picked 1, in the two-stage form, and the spec-first OpenAPI contract.

## Design (decided by the owner)

- Spec-first contract: an OpenAPI file generates TypeScript types that each feature's `api/service.ts` uses.
- Stage A now; the web refactor is separate issues.
- Feature-based web architecture and TanStack Query architecture as in the reference repo.
- Popular community skills for Go, and for the Vite + TanStack Router web stack, as the reference repo did for NestJS and TanStack.

## Design (my calls, to check while reading)

**Layout of what stage A creates**

```
AGENTS.md  CLAUDE.md  .mcp.json                       root index, context7 MCP
.claude/settings.json  context.md                     permissions, hooks wiring, session-start reminder
.claude/hooks/        guard bash-guard guide-context arch-check paths protected   (.mjs, bash-guard has a self-test)
.claude/agents/       spec-guardian architecture-guardian backend-guardian ui-guardian state-architect
.claude/commands/     check new-feature new-endpoint implement-ticket review-pr
.claude/skills/       project skills + vendored skills
.githooks/            pre-commit commit-msg
.github/              copilot-instructions.md  pull_request_template.md  workflows/{web.yml (kept), ci.yml}
guides/               README + general/ frontend/ backend/ contracts.md
scripts/check-ai-environment.mjs
backend/AGENTS.md  backend/CLAUDE.md  backend/scripts/check-architecture.mjs
backend/api/openapi.yaml                               skeleton only (info, /healthz, error schema)
web/AGENTS.md (extended)  web/scripts/{new-feature,check-architecture}.mjs  web/scripts/legacy-paths.json
skills-lock.json                                       pins every vendored skill
Makefile                                               + check, check-ai, check-arch, hooks, gen-openapi, gen-openapi-ts
```

**Gate.** `make check` = `check-ai` + `check-arch` (web and backend checkers) + `gofmt -l` clean + `go vet ./...` +
`go test ./...` + web `tsc --noEmit` + web `vite build`. `make hooks` sets `core.hooksPath=.githooks` (there is no root
`package.json` to run a `prepare` script).

**Web architecture rules (target; checker enforces on `src/features/**` and `src/shared/**`).** Same as the reference repo, adapted:
routes thin and import features by barrel only; features never import each other; `shared` never imports features; only
`features/<f>/api/service.ts` imports the API client; only the API client calls `fetch`; wire types come from the generated
OpenAPI schema and stop at `api/mappers.ts`; server state in TanStack Query, shareable view state in URL search params, UI
state in Zustand (`shared/stores` or `features/<f>/stores`), the rest in component state; no colour literals in `.tsx`
(tokens in `src/styles/tokens.css`, rules in `web/DESIGN.md`); `localStorage` only in `shared/lib`.
Differences from the reference repo: Vite SPA not TanStack Start (no SSR cookie forwarding, no `createIsomorphicFn`); `openapi-fetch`
client instead of axios (a stage B issue adds the dependency; the guide and checker already name it); router context
carries the `QueryClient`; i18n has three catalogues (`en`, `fr`, `ar`), so no Arabic-only rule.

**Legacy ratchet.** Today's flat folders (`src/api`, `src/hooks`, `src/components/<feature>`, `src/mocks`, `src/lib`, `src/stores`)
stay valid. `web/scripts/legacy-paths.json` lists every existing file in them. The checker allows editing a listed file but
fails on a new file in a legacy folder, so new code goes to `features/` and the list only shrinks as refactor issues land.
The file is protected like the checkers.

**Go architecture rules (checker is a zero-dependency Node script reading imports).** Derived from `docs/architecture.md` by the
builder; at minimum: `internal/node` and `internal/pd` never import each other; `internal/platform` and `pkg` import neither;
`domain` imports no HTTP, gRPC, pgx or sqlc package (interfaces are declared in `domain`, implemented in `store`); `api` and
`grpc` call `domain`, never `store` or sqlc directly; generated code (`backend/gen`, `internal/database/sqlc`) is never edited;
every handler is generated from or checked against `backend/api/openapi.yaml`; no `fmt.Print*` or `log.Print*` outside `cmd/`
(use `platform/log`). Errors, context, concurrency and testing rules come from the vendored `samber` skills and are linked from
the Go guides.

**Protected paths (hook `guard.mjs` and `bash-guard.mjs`).** `pnpm-lock.yaml`, `go.sum`, all `.env*` except `.env.example`,
`web/src/routeTree.gen.ts`, `web/src/shared/api/schema.gen.ts`, `backend/gen/**`, `backend/internal/database/sqlc/**`,
`deploy/pki/out/**`, every goose migration already tracked by git (new ones come from `make migrate-new`), `.claude/hooks/**`,
`.claude/settings*.json`, `.githooks/**`, `.mcp.json`, all checkers, `web/scripts/legacy-paths.json`, `skills-lock.json`,
and vendored skill folders.

**Bash guard.** Denies: reading or writing `.env*`, `--no-verify`, force-push, push to `master`, `gh pr merge`, `rm -rf` of the
repo, writes to protected paths, changing `core.hooksPath`. Asks first: `pnpm add/remove/update`, `go get`, `go mod tidy`,
`make clean`, `docker compose down -v`, `goose` down or reset commands, `git reset --hard`, `git clean -f`, `skills` CLI.
Its self-test cases ship in `protected.mjs` as in the reference repo and run in `check-ai`.

**Post-edit hook.** On a `.go` file: `gofmt -w` the file, `go vet` its package, run the Go checker. On a `web/` file: run the web
checker (no Prettier or oxlint yet). On guides, skills, agents, `AGENTS.md`: run `check-ai-environment`.

**Generator.** `node web/scripts/new-feature.mjs <kebab-name>` (also `make new-feature NAME=<name>` and `/new-feature`) creates
the feature folder with the five `api/` files, `components/index.ts`, `types`, `stores` and a barrel. It does not write a test
file: there is no test runner yet. Stage B adds Vitest and extends the generator to create `web/tests/features/<name>/api/mappers.test.ts`.
The Go side has no generator in stage A.

**Commands.** `/check` (gate + guardians), `/implement-ticket <issue>` and `/review-pr <pr>` (added by the owner; thin wrappers over the `implement-issue` and `review-pr` skills, GitHub issues as tickets, no commit or merge by the agent), `/new-feature <name>`, `/new-endpoint <METHOD path>` (spec-first checklist: edit
`openapi.yaml`, run `make gen-openapi` and `gen-openapi-ts`, implement handler, update service and mapper, tests), `/add-ui <name>`
is dropped (no shadcn here; UI primitives follow `web/DESIGN.md` and react-aria-components).

**Guardian agents (read-only: Read, Grep, Glob, Bash).** `spec-guardian` (diff vs GitHub issue), `architecture-guardian`
(cross-folder boundaries, contract generated, forbidden packages), `backend-guardian` (Go layers, errors, SQL, migrations),
`ui-guardian` (DESIGN.md tokens, states, a11y), `state-architect` (where state lives).

**Project skills I write (short forms that link guides, reference-repo style).** `engineering-guides` (task to guide to skill map),
`implement-issue`, `review-issue`, `review-pr` (GitHub issues, since `issues/` does not exist here), `saga-domain` (from the PRD,
short), `saga-ui` (from `web/DESIGN.md`, short), `typescript-code`, `react-code`, `tanstack-query` (data layer, keys,
invalidation), `contracts` (OpenAPI flow), `go-service` (module shape, error handling, context), `sqlc-goose` (queries,
migrations), `nats-outbox` (outbox/inbox, event schemas, local-first rules).

**Vendored community skills (pinned in `skills-lock.json`, MIT or Apache-2.0 licences kept).**
- Go, from `samber/cc-skills-golang`: `golang-code-style`, `golang-naming`, `golang-error-handling`, `golang-concurrency`,
  `golang-context`, `golang-testing`, `golang-stretchr-testify`, `golang-security`, `golang-database`, `golang-grpc`,
  `golang-swagger`, `golang-project-layout`, `golang-structs-interfaces`, `golang-lint`, `golang-continuous-integration`.
- Web, from the sources the reference repo pins: `tanstack-router`, `tanstack-query-best-practices`, `vercel-react-best-practices`,
  `vercel-composition-patterns`, `web-design-guidelines`, `frontend-design`, `tailwind-design-system`,
  `typescript-advanced-types`, `zod`, `vitest`, `playwright-best-practices`, `accessibility`, `security-and-hardening`,
  `api-and-interface-design`, `supabase-postgres-best-practices`; plus `msw` from `thongdn-it/react-agent-skills`.
- Not vendored: `tanstack-start`, `tanstack-form`, `tanstack-table`, `shadcn`, Expo and mobile skills, `turborepo`, `pnpm`,
  the other `samber` skills (fx, cobra, wire, graphql, `samber-*`).
- Precedence: guides win over vendored skills, as in the reference repo.

**TanStack Intent.** The reference repo's `.intent` gate loads TanStack's own version-matched skills. It needs `@tanstack/intent` as a root
dev dependency and a root `package.json`, which saga-core does not have. Not in stage A; proposed as a stage B follow-up.

## Verification (what "done" means for stage A)

1. `node scripts/check-ai-environment.mjs` passes, and fails when a guide link, skill front matter, hook wiring or lock pin is broken
   (shown by breaking each once).
2. `node .claude/hooks/bash-guard.mjs --test` passes.
3. `web/scripts/check-architecture.mjs` passes on the current tree (legacy ratchet) and fails on a deliberately bad feature
   (cross-feature import, deep route import, `service.ts` bypass), shown once.
4. `backend/scripts/check-architecture.mjs` passes on the current tree and fails on a deliberately bad import.
5. `make check` passes locally on `master` plus the stage A changes.
6. The generator creates a feature that passes the web checker; the test feature is deleted afterwards.
7. Hooks wired in `settings.json` all point at existing files.
8. `make gen-openapi` and `make gen-openapi-ts` run against the skeleton, or, if the machine blocks downloading the pinned tools,
   the exact command is documented and flagged as unverified.

## Left to the builder

- The exact Go layering rules, after reading `docs/architecture.md`, `docs/nats-architecture.md` and the current package docs.
- The text of every guide, kept short and linked from `guides/README.md`.
- The exact `legacy-paths.json` content (generated once from the tree).
- Which `samber` reference files to keep inside each vendored skill (kept whole, unedited).
- Names of the pinned tool versions for `oapi-codegen` and `openapi-typescript`.

## Open for the owner

- `docs/superpowers/` lives under the repo's `docs/`. Say if the spec and plan should live somewhere else.
- The agent will create branch `chore/ai-environment` and leave everything uncommitted. Say if you want it on another branch.
