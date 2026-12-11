# AI environment: how it works and how to change it

The repo steers and checks any AI assistant (Claude Code first) with the same rules a human follows. Hooks, checkers, git hooks
and CI do not care who typed.

## 1. One source of truth

```
guides/**                          the ONLY place project rules are written
   ^ linked by
AGENTS.md, web/AGENTS.md, backend/AGENTS.md   entry points: non-negotiables + "which guide for which task"
CLAUDE.md files                    exactly "@AGENTS.md"
.github/copilot-instructions.md    points Copilot at AGENTS.md and guides
.claude/                           hooks, agents, commands, skills
scripts/check-ai-environment.mjs   checks all of the above agree
web/scripts/check-architecture.mjs, backend/scripts/check-architecture.mjs   the mechanical rules; messages cite the guide
```

## 2. Precedence when sources disagree

1. Security, correctness and accessibility rules.
2. The owner's explicit instruction in the conversation.
3. The issue (scope, out of scope, acceptance criteria) and [domain-rules](domain-rules.md).
4. The area guides (`guides/backend`, `guides/frontend`, `guides/contracts.md`), then `guides/general`.
5. The project skills (short forms of the guides; a disagreement is a bug: report it).
6. **Vendored community skills** (generic upstream advice; they never override 1 to 5).
7. Existing code (evidence of intent, not an authority).

A real contradiction is never resolved silently: stop, tell the owner, fix the document.

## 3. What runs automatically

| Mechanism | When | Effect |
| --- | --- | --- |
| `AGENTS.md` / `CLAUDE.md` | every session | non-negotiables and the guide map are in context |
| `SessionStart` hook | start, resume, clear, compact | prints `.claude/context.md` |
| `.claude/hooks/guard.mjs` | before Write/Edit | blocks protected and generated paths (list: `.claude/hooks/protected.mjs`) |
| `.claude/hooks/bash-guard.mjs` | before every shell command | denies secret reads, writes to protected paths, `--no-verify`, force-push, pushes to `master`, `gh pr merge`; asks before `git commit`, `git push`, dependency changes, `make clean`, volume deletion, database rollbacks |

The shell guard is best effort: it follows `cd`, redirects, common writers (`tee`, `cp -t`, `sed -i`, `curl -o`, ...) and protected paths named inside `python`/`node` code, but a determined shell trick can still get past it. The git hooks, CI and review are the second line; protected paths include the guardrails themselves, the `Makefile` and `.github/workflows`.
| `.claude/hooks/guide-context.mjs` | before Read/Edit | names the guides that govern the file (map: `.claude/hooks/paths.mjs`) |
| `.claude/hooks/arch-check.mjs` | after Write/Edit | `gofmt` and `go vet` on Go files, the architecture checker of the area, the AI checker for guide/AI files |
| `.claude/settings.json` permissions | always | denies reading and editing `.env*`; pre-approves read-only and gate commands |
| git `pre-commit` / `commit-msg` | every commit | secret scan, `check-ai`, `check-arch`, `fmt-check` / Conventional Commits, no attribution lines |
| CI | every PR to `master` | the same gate |

## 4. Agents, commands, project skills

| Kind | Name | Purpose |
| --- | --- | --- |
| Agent (read-only) | `spec-guardian` | diff vs the issue's scope, out of scope and acceptance criteria |
| | `architecture-guardian` | cross-folder boundaries, contract usage, fixed stack, generators |
| | `backend-guardian` | Go layers, errors, SQL, migrations, outbox |
| | `ui-guardian` | `web/DESIGN.md`, states, accessibility |
| | `state-architect` | where state and data fetching belong |
| Command | `/check` | the full gate plus the guardians |
| | `/new-feature <name>` | web feature through the generator |
| | `/new-endpoint <METHOD path>` | the spec-first endpoint checklist |
| | `/implement-ticket <issue>` | implement a GitHub issue end to end (skill `implement-issue`) |
| | `/review-pr <pr>` | review a pull request (skill `review-pr`) |
| Skill | `engineering-guides` | which guide and skill for which task |
| | `implement-issue`, `review-issue`, `review-pr` | the issue workflow end to end |
| | `saga-domain`, `saga-ui` | product and system rules, design system, in short form |
| | `typescript-code`, `react-code`, `tanstack-query` | web code rules in short form |
| | `contracts` | the spec-first OpenAPI flow |
| | `go-service`, `sqlc-goose`, `nats-outbox` | Go service shape, database, event exchange |

## 5. Vendored community skills

Copied verbatim into `.claude/skills` (only the skill authors' `evals/` test data is left out, recorded as `pruned`), pinned by commit and a content `treeHash` in `skills-lock.json`, protected from hand edits, listed in
`VENDORED_SKILLS` (checker and guard). Update one only from its pinned source, with the owner's yes.

| Skill | Source | Commit | Licence |
| --- | --- | --- | --- |
| `accessibility` | addyosmani/web-quality-skills | afa8da9 | MIT |
| `api-and-interface-design` | addyosmani/agent-skills | 57d90c8 | MIT |
| `frontend-design` | anthropics/skills | c82f95b | Apache-2.0 |
| `golang-code-style` | samber/cc-skills-golang | 545e9d9 | MIT |
| `golang-concurrency` | samber/cc-skills-golang | 545e9d9 | MIT |
| `golang-context` | samber/cc-skills-golang | 545e9d9 | MIT |
| `golang-continuous-integration` | samber/cc-skills-golang | 545e9d9 | MIT |
| `golang-database` | samber/cc-skills-golang | 545e9d9 | MIT |
| `golang-error-handling` | samber/cc-skills-golang | 545e9d9 | MIT |
| `golang-grpc` | samber/cc-skills-golang | 545e9d9 | MIT |
| `golang-lint` | samber/cc-skills-golang | 545e9d9 | MIT |
| `golang-naming` | samber/cc-skills-golang | 545e9d9 | MIT |
| `golang-project-layout` | samber/cc-skills-golang | 545e9d9 | MIT |
| `golang-security` | samber/cc-skills-golang | 545e9d9 | MIT |
| `golang-stretchr-testify` | samber/cc-skills-golang | 545e9d9 | MIT |
| `golang-structs-interfaces` | samber/cc-skills-golang | 545e9d9 | MIT |
| `golang-testing` | samber/cc-skills-golang | 545e9d9 | MIT |
| `msw` | thongdn-it/react-agent-skills | 22b5ec4 | MIT |
| `playwright-best-practices` | currents-dev/playwright-best-practices-skill | 0b75b58 | MIT |
| `security-and-hardening` | addyosmani/agent-skills | 57d90c8 | MIT |
| `supabase-postgres-best-practices` | supabase/agent-skills | c9be0e9 | MIT |
| `tailwind-design-system` | wshobson/agents | 31c8c6b | MIT |
| `tanstack-query-best-practices` | DeckardGer/tanstack-agent-skills | b2fc14c | MIT |
| `tanstack-router` | tanstack-skills/tanstack-skills | 6f5521e | MIT |
| `typescript-advanced-types` | wshobson/agents | 31c8c6b | MIT |
| `vercel-composition-patterns` | vercel-labs/agent-skills | 5a37a63 | no LICENSE file in the upstream repo |
| `vercel-react-best-practices` | vercel-labs/agent-skills | 5a37a63 | no LICENSE file in the upstream repo |
| `vitest` | antfu/skills | 4d26183 | MIT |
| `web-design-guidelines` | vercel-labs/agent-skills | 5a37a63 | no LICENSE file in the upstream repo |
| `zod` | pproenca/dot-skills | cf93c57 | MIT |

Not vendored on purpose: `golang-swagger` (code-first annotations; the contract here is spec-first), framework skills for stacks saga does not use, and any skill whose files run or download code when loaded. Vendored skills may carry their own `allowed-tools` front matter; `git commit` and `git push` still ask because the shell guard does.
