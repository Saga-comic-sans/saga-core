# Existing UI: landing page (`/`)

Captured 2026-12-11 on the dev server (`pnpm dev`, http://127.0.0.1:3000) against the running node backend.

## Routes in scope

| Route | File | In scope |
|---|---|---|
| `/` | `web/src/routes/index.tsx` (single file, 141 lines) | yes |
| `/login`, `/join`, `/_app/*` | auth and dashboard | no (reference only) |

## Component inventory

| Used on landing | Source | Reused vs one-off |
|---|---|---|
| `Logo`, `LogoMark` | `components/brand/logo.tsx` | reused |
| `LogoAnimation`, `MarkSpinner` | `components/brand/loader.tsx` (motion/react) | reused |
| Phosphor icons | `@phosphor-icons/react` | reused |
| Header, hero, stats band, feature grid, steps, dark CTA band, footer | inline in `index.tsx` | one-off |
| Buttons | inline class string `cta`, not `components/ui/button.tsx` | one-off (drift from `Button`) |
| Cards | inline `rounded-card border bg-card shadow-island` | one-off (same recipe as `Card`) |

## Functionality that must keep working

- `useMe()` decides the primary action: **Open SAGA** → `/patients` when signed in, else **Sign in** → `/login`.
- **Join a node** → `/join` (hidden when signed in, hidden below `sm`).
- In-page anchors `#product`, `#how`, `#security`.
- No forms, no i18n on the landing (hard-coded English; the app has en / fr / ar with RTL).

## Architectural constraints

- Vite 7 + React 19, TanStack Router file routes (`routeTree.gen.ts` is generated), TanStack Query.
- Tailwind v4 with tokens in `src/styles/tokens.css` (`@theme inline`), motion utilities in `src/styles/motion.css`, glass in `src/styles/glass.css`.
- Motion library in use: `motion` (Framer Motion v12). No GSAP.
- `saga-core/AGENTS.md`: fixed stack (no new dependency without the owner), no new files in legacy flat web folders (feature modules via `make new-feature`), `make check` is the gate.
- No SSR. Client-only SPA.

## Tokens in code

Matches `web/DESIGN.md` v1.1: White / Ink / Snow / Mist, one green `#00D084`, alert red, Geist + Geist Mono, radii 30 / 10 / 6, shadows field / island / modal, glass + glass-strong, ease `cubic-bezier(0.16, 1, 0.3, 1)`.

## Known UX and visual problems

1. **Does not look like the dashboard.** The dashboard's identity is the floating glass rail, glass panels over a dark map, status dots, mono node IDs ("node-07 · 42 ms"), live sync state, dense tables. The landing uses none of it: a generic SaaS split hero, a logo in a grey box, a 6-card icon grid.
2. **Leads with the wrong thing.** "Everything a hospital runs on" puts in-hospital management first; the product focus is the inter-hospital layer.
3. **Hero visual is decorative.** Arcs to anonymous dots; nothing shows a request, a hospital, a bed count or offline behaviour.
4. **375 px:** hero visual clips the logo lockup (the wordmark is cut off, only the mark shows inside a card that overflows). Header has no nav and no Join link.
5. **768 px:** hero visual captured mid-animation shows a half-drawn wordmark ("sag"); dark CTA band wraps "Sign in" onto two lines.
6. **Stats band** mixes network facts with one department figure ("1,284 admissions this year in Cardiology") that reads as invented on a public page.
7. **Feature grid** is six equal icon cards: the template pattern, all green icon tiles, no hierarchy.
8. **Buttons** are an inline class string, not the `Button` component; hover is only a shadow change.
9. **Motion:** only one `animate-fade-up` on the hero copy and the logo animation; nothing explains the product through motion.
10. **Dark section** is a single band; the dashboard's dark map is its most recognisable surface and is not used.

## Before screenshots

`docs/design/discovery/before/landing-{375,768,1440}.png` (full page, light). Dashboard reference: `docs/design/discovery/reference-network-1456.jpg`.

Detector baseline: `impeccable detect --json src/routes/index.tsx` → `[]`; `impeccable detect --json http://127.0.0.1:3000/ --viewport 1440x900` → `[]`.
