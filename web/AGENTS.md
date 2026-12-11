# web/AGENTS.md: SAGA web client

**Read [`DESIGN.md`](DESIGN.md) before any UI change.** Tokens, type, shape, glass,
status rules and component recipes live there; values live in
`src/styles/tokens.css`.

## Stack
React 19 · Vite 7 · TypeScript strict · TanStack Router (file-based) · TanStack
Query v5 · Tailwind v4 · react-aria-components · zustand · sonner · motion ·
Phosphor icons only (`@phosphor-icons/react`). Path alias `@/` → `src/`. pnpm only.

## Shape (target) and legacy
- New code: `src/features/<feature>` (self-contained, generated, public barrel), `src/shared` (cross-feature kit, never imports features), thin `src/routes`. `src/routeTree.gen.ts` and `src/shared/api/schema.gen.ts` are generated; never edit them.
- Legacy flat folders (`src/api`, `src/hooks`, `src/components`, `src/lib`, `src/mocks`, `src/stores`, `src/i18n`) stay valid, but **no new files** go there (`web/scripts/legacy-paths.json`, enforced). The mock layer in `src/api` + `src/mocks` is replaced feature by feature when the node API lands.

## Must follow
- [architecture](../guides/frontend/architecture.md) · [feature-modules](../guides/frontend/feature-modules.md) · [routing](../guides/frontend/routing.md)
- [data-layer](../guides/frontend/data-layer.md) · [state-management](../guides/frontend/state-management.md) · [contracts](../guides/contracts.md)
- [ui](../guides/frontend/ui.md) · [i18n](../guides/frontend/i18n.md) · [accessibility-and-performance](../guides/frontend/accessibility-and-performance.md)
- [react-and-typescript](../guides/frontend/react-and-typescript.md) · [naming-and-style](../guides/frontend/naming-and-style.md) · [testing](../guides/frontend/testing.md)

## Rules
- Every query renders loading (skeleton), empty and error-with-retry states.
- No dead buttons: unavailable actions are disabled with a tooltip.
- One green, no green text, red only for clinical risk (see DESIGN.md §1).

## Commands
`pnpm dev` (port 3000) · `pnpm build` (vite build + tsc) · `pnpm typecheck` · from the repo root: `make check-arch` · `make new-feature NAME=<name>` · `make web-check`.
