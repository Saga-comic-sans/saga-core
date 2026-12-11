# AI environment for saga-core (stage A) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give saga-core a guarded environment for Claude Code: rules in `guides/`, hooks, zero-dependency checkers, a web feature generator, reviewer agents, project and vendored skills, git hooks, CI, one `make check` gate, and a spec-first OpenAPI pipeline.

**Architecture:** Rules are written once in `guides/`; `AGENTS.md` files index them; `.claude/hooks` block forbidden edits and commands and run checkers after edits; Node `.mjs` scripts enforce the mechanical rules; `make check` is the single gate used locally, in git hooks and in CI. The design is the same mechanism as the owner's other repo, but every rule, name and example here is about saga.

**Tech Stack:** Node 22 (`.mjs`, no dependencies), Go 1.27, GNU make, Docker (pinned images for codegen), git hooks (POSIX sh), GitHub Actions.

**Spec:** `docs/superpowers/specs/2026-12-11-ai-environment-design.md`

## Global Constraints

- **saga only.** Nothing from the other project may appear: no `tis3a`, no prayer/adhan/focus-point/habit/timer domain, no Arabic-first or RTL-only rules, no lapis/Alexandria/Miqat brand, no NestJS, Drizzle, Expo, mobile, `develop` branch, `@tis3a/*` names. Domain knowledge comes only from `PRD.md` (repo `Devfest26`), `docs/architecture.md`, `docs/nats-architecture.md`, `docs/adr/`, `web/DESIGN.md`. `check-ai-environment` fails on those terms (Task 2).
- No new entries in `web/package.json` or `backend/go.mod`. All scripts are dependency-free Node `.mjs`; Go tools run by `go run <pkg>@<version>` or pinned Docker images.
- Default branch is `master`; work branch `chore/ai-environment`; the agent commits nothing and pushes nothing.
- All guardrail files are protected from AI edits (list in Task 1). Guides win over vendored skills.
- Web target architecture: `web/src/features/<f>/{api/{keys,service,mappers,queries,mutations}.ts,components/,hooks/,stores/,lib/,types/index.ts,index.ts}`, `src/shared/`, thin `src/routes/`. Path alias `@/` → `src/`. Existing flat folders stay valid through a ratchet (Task 7).
- Contract is spec-first: `backend/api/openapi.yaml` is the source; generated TS is `web/src/shared/api/schema.gen.ts`; generated Go is `backend/internal/node/api/gen/` (protected).
- Existing files extended, not replaced: `web/AGENTS.md`, `web/DESIGN.md`, `.github/workflows/web.yml`, `Makefile`, `README.md`.

## Review Focus

- A path that escapes the repo (`../`, symlink, different letter case on macOS) must still hit the protected list. Test in Task 1.
- A bash command wrapped in `bash -c`, `env`, `sudo`, `xargs` or a heredoc must still be denied. Test in Task 1.
- `.env.example` must stay readable while `.env`, `.env.local`, `web/.env.production` are denied. Test in Task 1.
- A web file with Windows-style or aliased imports (`@/features/x/api/service`, `../../x`) must be resolved the same way by the checker. Test in Task 7.
- An empty `features/` directory and a missing `legacy-paths.json` entry must give a clear message, not a crash. Test in Task 7.
- A vendored skill whose SKILL.md has a load-time `!` command that downloads code must fail `check-ai`. Test in Task 2.

---

### Task 1: Hook core: protected list, path helper, edit guard, bash guard

**Files:**
- Create: `.claude/hooks/protected.mjs`, `.claude/hooks/paths.mjs`, `.claude/hooks/guard.mjs`, `.claude/hooks/bash-guard.mjs`

**Interfaces:**
- Produces (`protected.mjs`): `PROTECTED: [RegExp, string][]`, `EDIT_ONLY`, `SECRET: RegExp`, `PROTECTED_BRANCHES = ['master']`, `DENY`, `ASK`, `VENDORED_SKILLS: string[]`, `CASES: [command, 'deny'|'ask'|null, branch?][]`.
- Produces (`paths.mjs`): `repoPath(projectDir, file): string` (repo-relative posix path after realpath and case fix; absolute when outside the repo), `GUIDE_RULES: [RegExp, string[]][]`, `guidesFor(rel): string[]`.
- Produces (`bash-guard.mjs`): `decide(command, branch): ['deny'|'ask', reason] | null`, `lex(command)`; `node .claude/hooks/bash-guard.mjs --test [--quiet]` exits 1 listing failures.
- `guard.mjs` reads the hook JSON on stdin, exits 2 with `Blocked edit to <rel>: <reason>` on a protected path.

Protected paths (reason strings name the right alternative): `pnpm-lock.yaml`, `go.sum`, every `.env*` except `.env.example`, `web/src/routeTree.gen.ts`, `web/src/shared/api/schema.gen.ts`, `backend/gen/**`, `backend/internal/database/sqlc/**`, `backend/internal/node/api/gen/**`, `deploy/pki/out/**`, goose files in `backend/db/migrations/` that git tracks (read with `git ls-files`; new untracked ones stay editable), `.claude/hooks/**`, `.claude/settings.json`, `.claude/settings.local.json`, `.githooks/**`, `.mcp.json`, `scripts/check-*.mjs`, `web/scripts/check-architecture.mjs`, `web/scripts/legacy-paths.json`, `backend/scripts/check-architecture.mjs`, lint/format configs, `skills-lock.json`, and every folder named in `VENDORED_SKILLS` under `.claude/skills/`.

- [ ] **Step 1: Write the failing self-test cases** in `protected.mjs` `CASES` and a `GENERIC_CASES` array in `bash-guard.mjs`: `cat .env` deny; `cat web/.env.production` deny; `cat .env.example` null; `cp .env.example .env` deny; `bash -c "cat .env"` deny; `echo x > .CLAUDE/settings.json` deny; `echo x > backend/gen/pd/x.go` deny; `sed -i '' s/a/b/ web/src/routeTree.gen.ts` deny; `git push origin master` deny; `git push --force` deny; `git commit --no-verify -m x` deny; `git commit -nm x` deny; `gh pr merge 3` deny; `env -S 'git push --force'` deny; `rm -rf .git` deny; `pnpm add zod` ask; `go get github.com/x/y` ask; `go mod tidy` ask; `make clean` ask; `docker compose down -v` ask; `git reset --hard` ask; `git status && git diff` null; `make check` null; `go test ./...` null; `pnpm install` null; `cat > notes.md <<'EOF'\npnpm add x\nEOF` null.
- [ ] **Step 2: Run** `node .claude/hooks/bash-guard.mjs --test`. Expected: FAIL (file or functions missing).
- [ ] **Step 3: Implement** the four files. Reuse the owner's reference implementation at the reference repo's `.claude/hooks/` as a structural guide only: copy the lexer, `writtenPaths`, nested-shell and `git` decision logic; replace every list entry and message with saga's (Global Constraints), `PROTECTED_BRANCHES = ['master']`, drop Expo/EAS/drizzle/shadcn entries. `GUIDE_RULES` maps `backend/internal/node/api/**` → `guides/backend/http-api.md`, `backend/internal/node/{store,outbox,inbox}/**` and `backend/db/**` → `guides/backend/database.md`, `backend/internal/node/domain/**` → `guides/backend/architecture.md`, `backend/api/openapi.yaml` → `guides/contracts.md`, `web/src/features/*/api/**` → `guides/frontend/data-layer.md`, `web/src/routes/**` → `guides/frontend/routing.md`, `web/src/stores|features/*/stores/**` → `guides/frontend/state-management.md`, `web/src/components/ui/**` and `web/src/styles/**` → `guides/frontend/ui.md`, `web/**` fallback → `guides/frontend/architecture.md`, `backend/**` fallback → `guides/backend/architecture.md`, AI files → `guides/general/ai-workflow.md`.
- [ ] **Step 4: Run** `node .claude/hooks/bash-guard.mjs --test`. Expected: `bash-guard self-test passed`.
- [ ] **Step 5: Pipe a sample hook payload into `guard.mjs`**: `echo '{"tool_input":{"file_path":"/abs/path/saga-core/go.sum"}}' | CLAUDE_PROJECT_DIR=$PWD node .claude/hooks/guard.mjs; echo $?`. Expected: message on stderr and `2`; with `web/src/main.tsx` expected `0`.

### Task 2: AI-environment checker (red until later tasks land)

**Files:**
- Create: `scripts/check-ai-environment.mjs`

**Interfaces:**
- Produces: `node scripts/check-ai-environment.mjs [--quiet]`, exit 1 with `AI environment check failed (N):` and one line per error, otherwise `AI environment check passed`. Consumes `protected.mjs` (`VENDORED_SKILLS`), `paths.mjs` (`GUIDE_RULES`).

Checks, each a numbered section in the script: (1) every markdown link and every backticked repo path in guides, `AGENTS.md`, `.claude/**.md`, `.github/*.md` resolves; every `make <target>` mentioned exists in `Makefile`; (2) every guide is linked from `guides/README.md`; (3) each `CLAUDE.md` is exactly `# CLAUDE.md\n\n@AGENTS.md\n`, each `AGENTS.md` ≤ 120 lines and links `guides/`; root repo map names `backend/AGENTS.md` and `web/AGENTS.md`; (4) skills have front matter `name` equal to the folder and a `description`; project skills' description contains `Use when`; no skill has a load-time `!` command containing `npx `, `dlx `, `@latest`, `curl `; agents have `tools: Read, Grep, Glob, Bash`; commands have `description`; (5) the skills, agents and commands listed under "AI tooling" in `AGENTS.md` equal what exists; (6) every hook path in `settings.json` exists and `bash-guard --test` passes; (7) `GUIDE_RULES` only names guides that exist; (8) `VENDORED_SKILLS` in `protected.mjs` equals the one in this script, each is in `skills-lock.json` with a `commit`, has a `LICENSE*` file beside its SKILL.md or a note in `skills-lock.json` field `license`, and is listed with its source in `guides/general/ai-workflow.md`; (9) **forbidden terms**: no file under `guides/`, `AGENTS.md`, `CLAUDE.md`, `.claude/` (except vendored skill folders), `.github/`, `scripts/`, `web/AGENTS.md`, `backend/AGENTS.md` matches `/tis3a|تسعة|Miqat|adhan|\bprayer|lapis|Alexandria|NestJS|Drizzle|\bExpo\b|@tis3a/` (case-insensitive); (10) required files exist (checkers, generator, git hooks, workflows, `backend/api/openapi.yaml`).

- [ ] **Step 1: Implement** the script. Run it: `node scripts/check-ai-environment.mjs`. Expected: FAIL with many missing-file errors (this is the red state; later tasks turn it green).
- [ ] **Step 2: Write the negative proofs** by creating a scratch copy in `$SCRATCH/ai-neg/` (a minimal tree with one guide, one skill) and showing each failure once: broken link, skill name mismatch, `!`npx x`` in a skill, the word `tis3a` in a guide, a vendored skill without a lock entry. Run the script with `CHECK_ROOT=<dir>` (the script reads `process.env.CHECK_ROOT ?? repo root`). Expected: each case reports its own error line.
- [ ] **Step 3: Commit** is skipped (owner commits).

### Task 3: Settings, session reminder, MCP, post-edit hook, guide-context hook

**Files:**
- Create: `.claude/settings.json`, `.claude/context.md`, `.mcp.json`, `.claude/hooks/guide-context.mjs`, `.claude/hooks/arch-check.mjs`

**Interfaces:**
- Consumes: `guidesFor` and `repoPath` from `paths.mjs`; checkers from Tasks 7 and 8 at `web/scripts/check-architecture.mjs` and `backend/scripts/check-architecture.mjs` (skipped if absent).
- Produces: `settings.json` wiring: SessionStart prints `context.md`; PreToolUse `Bash` → `bash-guard.mjs`; `Write|Edit|MultiEdit` → `guard.mjs`; `Read|Write|Edit|MultiEdit` → `guide-context.mjs`; PostToolUse `Write|Edit|MultiEdit` → `arch-check.mjs`.

`settings.json` permissions: allow read-only git and `gh` (`issue view|list`, `pr view|list|diff|checks`), `make check`, `make check-*`, `make test`, `go vet ./...`, `go test ./...`, `go build ./...`, `gofmt -l *`, `node scripts/check-ai-environment.mjs`; deny `Read` and `Edit` of `.env`, `.env.*`, `**/.env*` and `Edit` of hooks, settings, `.githooks`, `.mcp.json`. `.mcp.json` has one server, `context7` (`https://mcp.context7.com/mcp`). `context.md`: ten lines on the repo (backend Go, web Vite + TanStack Router/Query, spec-first OpenAPI), where rules live, scope, the fixed stack, never touch protected files, run `make check`, never commit unless asked.

`arch-check.mjs` behaviour: for an edited `*.go` file run `gofmt -w <file>`, `go vet ./<dir>/` from `backend/`, then the Go checker; for a file under `web/` run the web checker; for guides, skills, agents, commands, `AGENTS.md`, `CLAUDE.md`, `.env.example` run `check-ai-environment --quiet`. Failures print to stderr and exit 2.

- [ ] **Step 1: Write the files.** Run `node scripts/check-ai-environment.mjs --quiet 2>&1 | grep -c settings` and confirm the hook-path section of the checker now reports no settings error.
- [ ] **Step 2: Payload test.** `echo '{"tool_input":{"file_path":"backend/internal/node/api/doc.go"},"session_id":"t"}' | CLAUDE_PROJECT_DIR=$PWD node .claude/hooks/guide-context.mjs`. Expected: JSON whose `additionalContext` names `guides/backend/http-api.md`; a second identical call prints nothing.

### Task 4: General and contract guides

**Files:**
- Create: `guides/README.md`, `guides/general/{ai-workflow,principles,quality-gates,definition-of-done,scope-and-issues,git-and-commits,domain-rules}.md`, `guides/contracts.md`

Content decisions: `domain-rules.md` is a one-page pointer to the PRD sections (functional requirement groups ADM, NET, SHF, OFF, ADT, EMR, WRD, SUR, MAT, LAB, PHA, RAD, PUB, CUS, SEC, PAT, REC, RES, WFL, SRCH, ANA, SET, AST), the decision log, `docs/architecture.md` core rules (single-writer ownership with `home_hospital_id`, UUIDv7 ids, self-describing events, outbox/inbox, the app never blocks on the hub or PD, no cross-hospital consensus for patient data). `principles.md`: smallest change that solves the issue; local-first; the stack is fixed (Go, PostgreSQL, sqlc, goose, NATS, gRPC, React 19, Vite, TanStack Router and Query, Tailwind v4, react-aria-components, zustand, sonner, motion, Phosphor); one rule one place; generators over hand-made folders; new dependency needs the owner. `git-and-commits.md`: branch `master`, work branches `feat|fix|chore/<issue>-<slug>`, Conventional Commits, PR to `master` with `Refs #<n>`, no attribution lines, never `--no-verify`, never force-push, agents never commit unless asked. `quality-gates.md`: `make check` contents and the "never" list (disable a rule, edit generated files, skip tests). `ai-workflow.md`: the single-source-of-truth map, precedence list (security, owner, issue, guides, project skills, vendored skills, existing code), the hooks table, agents/commands/skills tables, and the vendored-skill table with source repo, commit and licence (filled in Task 10). `contracts.md`: the spec-first flow: edit `backend/api/openapi.yaml` → `make gen-openapi` (Go types and server interface) → `make gen-openapi-ts` (`schema.gen.ts`) → implement handler → `api/service.ts` types from the schema → `api/mappers.ts` → tests; errors use the `{error, message, fields?}` envelope; additive changes only on released fields; the spec derives from `docs/api.md` where present.

- [ ] **Step 1: Write the eight files.** Every guide ≤ 120 lines, links its neighbours with relative links.
- [ ] **Step 2: Run** `node scripts/check-ai-environment.mjs 2>&1 | grep -E "guides/(README|general|contracts)"`. Expected: no link, README-coverage or forbidden-term errors for these files.

### Task 5: Backend guides

**Files:**
- Create: `guides/backend/{architecture,http-api,database,errors,security,testing,config-env,naming-and-style}.md`

Read first: `docs/architecture.md`, `docs/nats-architecture.md`, `docs/pki-and-mtls.md`, `docs/node-lifecycle.md`, `docs/adr/*`, `backend/internal/**/doc.go`, `backend/sqlc.yaml`, `Makefile`.

Content decisions: `architecture.md` states the layering that Task 8's checker enforces: `internal/node` and `internal/pd` never import each other; `internal/platform` and `pkg` import neither; `internal/node/domain` imports no `net/http`, `google.golang.org/grpc`, `github.com/jackc/pgx`, `internal/database/sqlc` or NATS package (it declares interfaces, `store` implements them); `internal/node/api` and `internal/node/grpc` call `domain`, never `store` or sqlc; outbox and inbox rows are written in the same transaction as the business rows; no `fmt.Print*`/`log.Print*` outside `cmd/` (use `internal/platform/log`); `context.Context` first parameter. `http-api.md`: `/api/v1`, camelCase JSON, UUIDv7, error envelope and status codes, `If-Match` versions, pagination, handlers implement the generated strict-server interface. `database.md`: goose migrations immutable once tracked by git, `make migrate-new`, sqlc queries in `backend/internal/database/queries/<module>.sql`, pgx/v5, transactions opened by domain, `make gen`. `errors.md`: sentinel domain errors mapped to HTTP in one place; wrap with `%w`. `security.md`: mTLS between hospitals, `deploy/pki/out` never committed, secrets only via env, audit rows, second factor on patient-record routes. `testing.md`: table tests, `-race`, integration tests in `backend/test/integration` against compose Postgres, chaos in `backend/test/chaos`. Each guide ends with "Community depth:" naming the vendored Go skills of Task 10.

- [ ] **Step 1: Write the eight files.** Facts only from the docs above; where a doc says Planned, the guide says "Planned".
- [ ] **Step 2: Run** the check-ai grep from Task 4 for `guides/backend`. Expected: no errors.

### Task 6: Frontend guides

**Files:**
- Create: `guides/frontend/{architecture,feature-modules,data-layer,state-management,routing,ui,testing,naming-and-style,react-and-typescript,i18n,accessibility-and-performance}.md`

Read first: `web/AGENTS.md`, `web/DESIGN.md`, `web/src/hooks/queries.ts`, `web/src/api/util.ts`, `web/src/stores/ui.ts`, `web/src/i18n/index.ts`, `web/src/routes/__root.tsx`, `web/src/routes/_app.tsx`.

Content decisions: `architecture.md` has the target folder map (Global Constraints), the dependency table (routes → feature barrel only; feature → feature forbidden; shared → features forbidden; only `features/<f>/api/service.ts` imports the API client; only `shared/api/client.ts` calls `fetch`; no colour literals in `.tsx`; no `localStorage` outside `shared/lib`), the fixed stack and forbidden packages (other state libs, UI kits, CSS-in-JS, HTTP clients, validators, `moment`, `next`, `react-router-dom`), and the legacy ratchet. `feature-modules.md`: the generated shape and barrel rules (barrel exports page components, `queryOptions`, hooks, types; never `service` or `mappers`). `data-layer.md`: the five `api/` files with the query-key hierarchy (`['patients','list',query]`), loaders call `ensureQueryData`, components use `useQuery`, mutations invalidate by feature key, optimistic updates only for instant controls, `staleTime` default, sync-state toasts keep the "Saved on node · synced" wording from `web/DESIGN.md`; wire types from `schema.gen.ts` stop at `mappers.ts`; the typed `openapi-fetch` client is introduced by a stage B issue. `state-management.md`: owner table (server data → Query; shareable view state → URL search params; shared UI → zustand in `shared/stores`; feature UI → `features/<f>/stores`; else `useState`). `ui.md` links `web/DESIGN.md` and does not restate tokens. `i18n.md`: three catalogues `en`, `fr`, `ar` kept in key parity; no hard-coded visible strings. `testing.md`: Vitest + React Testing Library + MSW is the target (stage B adds them); mappers and the API client must have tests once the runner exists.

- [ ] **Step 1: Write the eleven files.** Mark every rule "target" or "enforced by `web/scripts/check-architecture.mjs`" accurately against Task 7.
- [ ] **Step 2: Run** the check-ai grep for `guides/frontend`. Expected: no errors.

### Task 7: Web checker, legacy ratchet, feature generator

**Files:**
- Create: `web/scripts/check-architecture.mjs`, `web/scripts/legacy-paths.json`, `web/scripts/new-feature.mjs`. Negative proofs use `$SCRATCH`, not the repo.
- Modify: `web/package.json` scripts only (`"check:arch": "node scripts/check-architecture.mjs"`, `"new:feature": "node scripts/new-feature.mjs"`); no dependency changes.

**Interfaces:**
- Produces: `node web/scripts/check-architecture.mjs [--quiet]` (env `WEB_ROOT` overrides the web directory, for the negative proofs) exit 1 listing `<file>: <message>`; `node web/scripts/new-feature.mjs <kebab-name>` creates `web/src/features/<name>/` with `index.ts`, `types/index.ts`, `components/index.ts`, `api/{keys,service,mappers,queries,mutations}.ts`, `stores/.gitkeep`; exits 1 if the name is invalid or the feature exists.

Rules the checker enforces (messages cite `guides/frontend/...`): each feature folder has the required files (`index.ts`, `types/index.ts`, `components/index.ts`, `api/keys.ts`, `api/service.ts`, `api/mappers.ts`, `api/queries.ts`, `api/mutations.ts`); imports resolved from `@/…` and relative specifiers; routes import a feature only through `@/features/<f>`; features never import another feature; `shared/` never imports `features/`; the API client module (`@/shared/api/client`) only from `features/*/api/service.ts`; `fetch(` only in `shared/api/client.ts`; `axios`, `ky`, `got`, `node-fetch` imports forbidden anywhere; naming (components PascalCase.tsx inside `components/` of features, kebab-case elsewhere, `use-*.ts` in `hooks/`, `*-store.ts` in `stores/`); colour literals (`#hex`, `rgb(`, `hsl(`, `oklch(`) in `.tsx` outside `src/components/ui/` and `src/styles/`; `localStorage|sessionStorage` outside `src/shared/lib/` and the legacy `src/stores/`; forbidden dependencies in `package.json`; **ratchet**: every `.ts`/`.tsx` under `src/api`, `src/hooks`, `src/components`, `src/lib`, `src/mocks`, `src/stores` must be listed in `legacy-paths.json` (array of repo-relative strings); a file there that is not listed is an error `new file in a legacy folder; create a feature instead`; a listed file that no longer exists is an error `stale entry in legacy-paths.json` so the list can only shrink honestly.

- [ ] **Step 1: Write the negative-proof script** `$SCRATCH/web-neg.sh` that builds temp web trees under `$SCRATCH/web-neg/<case>/` and runs the checker with `WEB_ROOT`. Cases and expected message fragments: cross-feature import → `features are self-contained`; route deep import `@/features/a/api/service` → `through its barrel`; `shared/` importing a feature → `shared/ must not import`; a component file calling `fetch(` → `raw fetch`; `service.ts` missing in a feature → `missing api/service.ts`; new file `src/hooks/x.ts` not in the list → `new file in a legacy folder`; a stale list entry → `stale entry`; alias vs relative import of the same feature both flagged; empty `features/` directory → pass; missing `legacy-paths.json` → exit 1 with `legacy-paths.json missing; run node web/scripts/check-architecture.mjs --print-legacy`.
- [ ] **Step 2: Run** the script. Expected: FAIL (checker absent).
- [ ] **Step 3: Implement** the checker (the owner's the reference repo's `apps/web/scripts/check-architecture.mjs` is a structural reference; the import regex, walker and resolver may be reused; every rule and message is saga's). Add the flag `--print-legacy`: `node web/scripts/check-architecture.mjs --print-legacy` prints the current legacy file list as JSON; use it once to create `legacy-paths.json` from the current tree.
- [ ] **Step 4: Run** the negative script. Expected: every case reports its fragment. Run `node web/scripts/check-architecture.mjs`. Expected: `Architecture check passed` on the real tree.
- [ ] **Step 5: Generator proof.** `node web/scripts/new-feature.mjs demo-probe && node web/scripts/check-architecture.mjs && node web/scripts/new-feature.mjs demo-probe; echo $?` Expected: created, passed, then `already exists` and `1`. Delete `web/src/features/demo-probe` afterwards and confirm `git status --short web/src/features` is empty.
- [ ] **Step 6: Typecheck still works**: `cd web && pnpm typecheck`. Expected: exit 0. The generated files use `import type` from the not-yet-existing `@/shared/api/client`; the generator therefore writes `service.ts` with a typed placeholder and a `// stage B:` comment instead of importing the missing module.

### Task 8: Go checker

**Files:**
- Create: `backend/scripts/check-architecture.mjs`, `backend/AGENTS.md`, `backend/CLAUDE.md`

**Interfaces:**
- Produces: `node backend/scripts/check-architecture.mjs [--quiet]` (env `BACKEND_ROOT` override), exit 1 listing `<file>: <message>`. Reads Go imports from every non-test and test `.go` file outside `gen/` and `internal/database/sqlc/`, using a regex over the `import (...)` block and single-line imports.

Rules: those in `guides/backend/architecture.md` (Task 5): node↔pd isolation; `platform` and `pkg` import neither; `domain` import blacklist; `api`/`grpc` do not import `store` or `internal/database/sqlc`; `fmt.Print*`, `log.Print*`, `println(` outside `cmd/` and `*_test.go`; `package` clause equals the directory name (or `<dir>_test`).

- [ ] **Step 1: Write the negative proof** `$SCRATCH/go-neg.sh` building temp trees under `$SCRATCH/go-neg/<case>/backend/...` with `BACKEND_ROOT`. Cases: domain importing `github.com/jackc/pgx/v5` → fail; api importing `.../internal/node/store` → fail; `internal/node/x` importing `internal/pd/y` → fail; `fmt.Println` in `internal/node/api/h.go` → fail; same in `cmd/node/main.go` → pass; a file under `gen/` with forbidden imports → pass (ignored).
- [ ] **Step 2: Run** it. Expected: FAIL (checker absent).
- [ ] **Step 3: Implement** the checker. Module path is read from `backend/go.mod` (`github.com/hikiuzrx/saga`).
- [ ] **Step 4: Run** negative script (each case behaves as listed) and `node backend/scripts/check-architecture.mjs` on the real tree. Expected: `Architecture check passed` (the tree has only `doc.go` files today).
- [ ] **Step 5: Write** `backend/AGENTS.md` (shape, rules index linking guides, commands `make test`, `make gen`, `make migrate-new NAME=…`, `make check-arch`) and `backend/CLAUDE.md`.

### Task 9: OpenAPI skeleton, Makefile gate and targets

**Files:**
- Create: `backend/api/openapi.yaml`, `backend/api/oapi-codegen.yaml`
- Modify: `Makefile`, `README.md` (one section), `.gitignore` (nothing ignored that must be tracked)

**Interfaces:**
- Produces (Makefile): `check`, `check-ai`, `check-arch`, `fmt-check`, `web-check`, `hooks`, `gen-openapi`, `gen-openapi-ts`, `new-feature NAME=<n>`. `check` = `check-ai check-arch fmt-check test web-check` where `fmt-check` fails on `gofmt -l backend` output, `test` is the existing target, `web-check` = `cd web && pnpm typecheck && pnpm build`.
- `openapi.yaml`: OpenAPI 3.0.3, `info.title: saga node API`, `servers: [{url: /api/v1}]`, `GET /healthz` (outside `/api/v1`: documented under `x-` note or kept at root server), components schema `Error` = `{error: string, message: string, fields?: object}`. Only these; real endpoints are stage B issues.
- `gen-openapi`: `cd backend && go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@<pinned> -config api/oapi-codegen.yaml api/openapi.yaml` writing `internal/node/api/gen/api.gen.go` (package `gen`, strict server on, models on).
- `gen-openapi-ts`: `cd web && pnpm dlx openapi-typescript@<pinned> ../backend/api/openapi.yaml -o src/shared/api/schema.gen.ts`.

- [ ] **Step 1: Write the files and targets.** Pin versions by looking up the latest stable at build time (`go list -m -versions` offline is not available; use the GitHub releases page via `gh api repos/oapi-codegen/oapi-codegen/releases/latest --jq .tag_name` and `npm view openapi-typescript version`); record them in a comment above each target.
- [ ] **Step 2: Run** `make check-ai check-arch fmt-check`. Expected: pass (check-ai may still list missing skills until Task 10 and 11).
- [ ] **Step 3: Try** `make gen-openapi`. If it succeeds, confirm `go build ./...` in `backend/` and keep the output; if the machine blocks the download, delete nothing, document the exact command in `guides/contracts.md` and report it as unverified. Same for `make gen-openapi-ts`.
- [ ] **Step 4: Run** `make web-check`. Expected: exit 0.

### Task 10: Vendored skills

**Files:**
- Create: `.claude/skills/<name>/**` (copied verbatim, with `LICENSE`), `skills-lock.json`
- Modify: `guides/general/ai-workflow.md` (vendored table), `.claude/hooks/protected.mjs` and `scripts/check-ai-environment.mjs` (`VENDORED_SKILLS`, identical lists)

Sources (clone with `git clone --depth 1` into `$SCRATCH/skillsrc/<owner>_<repo>`; record `git rev-parse HEAD`): `samber/cc-skills-golang` (`skills/golang-*`: code-style, naming, error-handling, concurrency, context, testing, stretchr-testify, security, database, grpc, swagger, project-layout, structs-interfaces, lint, continuous-integration); `tanstack-skills/tanstack-skills` (tanstack-router); `DeckardGer/tanstack-agent-skills` (`skills/tanstack-query` → name `tanstack-query-best-practices`); `vercel-labs/agent-skills` (`skills/react-best-practices` → `vercel-react-best-practices`, `skills/composition-patterns` → `vercel-composition-patterns`, `skills/web-design-guidelines`); `anthropics/skills` (`skills/frontend-design`); `wshobson/agents` (tailwind-design-system, typescript-advanced-types); `pproenca/dot-skills` (`skills/.curated/zod`); `antfu/skills` (`skills/vitest`); `currents-dev/playwright-best-practices-skill`; `addyosmani/web-quality-skills` (accessibility); `addyosmani/agent-skills` (security-and-hardening, api-and-interface-design); `supabase/agent-skills` (supabase-postgres-best-practices); `thongdn-it/react-agent-skills` (`msw`). Source paths for each are in the reference repo's `skills-lock.json` `skillPath` field when it exists there.

- [ ] **Step 1: Clone** every source. If a clone fails, skip that skill, name it in the final report, and do not substitute another source.
- [ ] **Step 2: Scan** each SKILL.md and every other file with `grep -rnE '^!`|curl |wget |\| *(ba)?sh|base64 -d|eval ' <dir>`; read each hit. A skill with a load-time `!` command that downloads or executes remote code is dropped and reported.
- [ ] **Step 3: Read** the front matter and first 60 lines of every vendored SKILL.md to confirm it matches its description and contains no instructions that conflict with Global Constraints; list any conflict in the report (guides win, so keep the skill).
- [ ] **Step 4: Copy** each into `.claude/skills/<name>/` with its licence file; if the front-matter `name` differs from the folder name, edit nothing and use the front-matter name as the folder.
- [ ] **Step 5: Write** `skills-lock.json` (`{ "skills": { "<name>": { "source", "commit", "skillPath", "license" } } }`), update both `VENDORED_SKILLS` lists and the table in `ai-workflow.md`.
- [ ] **Step 6: Run** `node scripts/check-ai-environment.mjs 2>&1 | grep -iE "vendored|lock|VENDORED"`. Expected: no output.

### Task 11: Project skills, agents, commands, AGENTS index

**Files:**
- Create: `.claude/skills/{engineering-guides,implement-issue,review-issue,review-pr,saga-domain,saga-ui,typescript-code,react-code,tanstack-query,contracts,go-service,sqlc-goose,nats-outbox}/SKILL.md`, `.claude/agents/{spec-guardian,architecture-guardian,backend-guardian,ui-guardian,state-architect}.md`, `.claude/commands/{check,new-feature,new-endpoint,implement-ticket,review-pr}.md`, `AGENTS.md`, `CLAUDE.md`
- Modify: `web/AGENTS.md` (keep every existing line that is still true; replace the "Swap these for real fetch calls" and `hooks/queries` lines with the target architecture and a link to `guides/frontend/architecture.md`; add `make check-arch` and `make new-feature`), `README.md` (one "AI environment" paragraph)

Content decisions: each project skill ≤ 60 lines, front matter `name`, `description` ending `Use when …`, links guides, no rule text that is not already in a guide. `saga-domain` summarises only what `guides/general/domain-rules.md` points to (single-writer ownership, events, local-first, offline behaviour). `saga-ui` summarises `web/DESIGN.md`: one green `#00D084`, red only for clinical risk, glass only on floating surfaces, loading/empty/error states, sync state always visible. `implement-issue` uses GitHub issues (`gh issue view <n>`), branch `feat/<n>-<slug>`, PR to `master`. `engineering-guides` maps task → guide → project skill → vendored skill. Agents carry `tools: Read, Grep, Glob, Bash`, name = filename, a 10-line body: what to run (`make check-arch`), what to review, which guide. `new-endpoint` is the spec-first checklist from `guides/contracts.md`. `implement-ticket <issue-number>` (front matter `description`, body uses `$ARGUMENTS`) loads the `implement-issue` skill and runs it on that GitHub issue: read it with `gh issue view`, check blockers, plan, branch `feat/<n>-<slug>` from `master`, build with the generators and the spec-first flow, `make check`, then the guardians, then report; it never commits, pushes or opens a PR unless the owner says so in the same session. `review-pr <pr-number>` loads the `review-pr` skill: `gh pr view|diff|checks`, the linked issue, then `spec-guardian`, `architecture-guardian`, `backend-guardian`, `ui-guardian`, `state-architect` on the diff; output is findings as `file:line, what, rule (guide link), fix` with severity must-fix / should-fix / nit; it posts one review with `gh pr review --comment` or `--request-changes` only when the owner asks, never `--approve`, never merges. Root `AGENTS.md` ≤ 120 lines: product one-liner, ten non-negotiables (scope, read guides, generators, fixed stack, contract is `openapi.yaml`, secrets, protected files, `make check`, git rules, `DESIGN.md` for UI), repo map, commands, "AI tooling" lists that the checker compares.

- [ ] **Step 1: Write** the files.
- [ ] **Step 2: Run** `node scripts/check-ai-environment.mjs`. Expected: `AI environment check passed`. If forbidden-term errors appear, fix the text; never edit the checker.

### Task 12: Git hooks, CI, PR template

**Files:**
- Create: `.githooks/pre-commit`, `.githooks/commit-msg`, `.github/copilot-instructions.md`, `.github/pull_request_template.md`, `.github/workflows/ci.yml`
- Modify: none (`web.yml` stays)

Content decisions: `commit-msg` accepts Conventional Commits (`build chore ci docs feat fix hotfix perf refactor revert style test`, optional scope, subject ≤ 100) and rejects `Co-Authored-By`/`Generated with` lines. `pre-commit` (POSIX sh): refuse any staged `.env*` other than `.env.example`; secret regex scan of the staged diff (private key header, AWS key id, `ghp_`, `sk_live_`, `AIza`); then `make -s check-ai check-arch fmt-check`. `ci.yml`: on pull_request to `master` and push to `master`; job `backend` (setup-go from `backend/go.mod`, `go vet`, `go test ./...`, `gofmt` check), job `ai` (`node scripts/check-ai-environment.mjs`, both architecture checkers). `pull_request_template.md`: `Refs #`, areas touched (backend, web, contract), scope check, definition of done, how tested. `make hooks` already sets `core.hooksPath` (Task 9).

- [ ] **Step 1: Write** the files; `chmod +x .githooks/*`.
- [ ] **Step 2: Test commit-msg** in isolation: `printf 'feat(web): add x\n' > $SCRATCH/m1 && .githooks/commit-msg $SCRATCH/m1; echo $?` Expected `0`; `printf 'bad message\n'` → `1`; `printf 'feat: x\n\nCo-Authored-By: y\n'` → `1`.
- [ ] **Step 3: Test pre-commit secret scan** in a temp git repo under `$SCRATCH/hook-repo` with a copy of the hook and stub `make`: staging a file containing `-----BEGIN RSA PRIVATE KEY-----` exits 1; staging `.env` exits 1; staging a plain file with a stub `make` exits 0.
- [ ] **Step 4: Run** `node scripts/check-ai-environment.mjs`. Expected: pass.

### Task 13: Whole-gate verification and report

- [ ] **Step 1: Run** `make check`. Expected: exit 0 (needs Go and `web/node_modules`; if a step cannot run, say which).
- [ ] **Step 2: Re-run every negative proof** from Tasks 2, 7, 8 and 12 once more and the bash-guard self-test.
- [ ] **Step 3: Forbidden-term sweep** outside vendored skills: `grep -rniE "tis3a|تسعة|miqat|adhan|prayer|lapis|alexandria|nestjs|drizzle|expo" --exclude-dir=node_modules --exclude-dir=.git --exclude-dir=skills --exclude-dir=superpowers .` plus the same inside `.claude/skills` project skills only. Expected: only matches that are saga's own text (for example `docs/` or `web/` source that already existed); none in files this plan created.
- [ ] **Step 4: Confirm** `git status --short` shows only intended new and modified files, `git log -1` is unchanged (nothing committed), `go.mod` and `web/package.json` dependency sections are unchanged (`git diff --stat` shows only the two `scripts` lines in `web/package.json`).
- [ ] **Step 5: Report** to the owner: what exists, each verification result, anything unverified (code generation downloads), vendored skills dropped or conflicting, and the stage B issue list suggested by Global Constraints (add Prettier/oxlint/Vitest/MSW, `openapi-fetch` client, feature refactors, Go handler skeleton from the spec, TanStack Intent, `golangci-lint`).
