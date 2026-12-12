# Existing UI, landing page, 2026-12-12 (before run 2)

Addendum to `EXISTING-UI.md` (run 1). Describes the page as it stands after run 1 revision 2.

## Route
`/` → `web/src/routes/index.tsx` (thin, passes `isSignedIn` from `useMe`) → `@/features/landing` `LandingPage`.

## Sections now
1. Header: logo, 4 anchor links, Join a node, Sign in / Open SAGA. Turns into a glass capsule after 8 px of scroll.
2. Hero: status chip, headline (SplitText word rise), lede, two CTAs, `NetworkDemo` (interactive network screen: pick hospital, send request, cut link, restore, deliver, accept; autoplay story).
3. `ShareSection` (#network): Resources table with working Shared switches; switches turn on in sequence on first view; count rolls.
4. `FlowSection` (#workflows): workflow builder card; scroll-scrubbed rail fill and step highlight.
5. `TrustSection` (#security): three mechanisms with log lines that type in by clip-path.
6. Closing card (Snow) with CTAs. 7. Footer (tagline, event).

## Must keep working
- Auth-aware CTAs (`/patients` when signed in, `/login` and `/join` otherwise).
- Skip link to `#main`, anchor links with smooth scroll (instant under reduced motion), hash updates.
- i18n: every string in `src/i18n/{en,fr,ar}.ts` (`landing.*`, ~97 keys each); RTL via logical properties.
- Network demo interactions and its accessible labels; Share switches (react-aria).
- GSAP is code-split into the landing chunk (`features/landing/lib/gsap.ts`), plugins: ScrollTrigger, SplitText, MotionPathPlugin, `useGSAP`.

## Constraints
Vite 7, React 19, TanStack Router file routes, Tailwind v4 with tokens in `src/styles/tokens.css`, `motion.css` easing tokens (`--ease-out-soft`), feature-module checker (`make check-arch`), no new dependencies without the owner.

## Problems seen (input to run 2)
- Page is short (about 3.5 screens at 1440) and every section uses the same two-column `Section` (sticky title left, card right): uniform rhythm, no pacing.
- Headings at 32 px are small for a projector; only the hero is display size.
- Motion is per-section and varied (switch sequence, scrub rail, typewriter) with no shared signature.
- No moment that names the network as a whole (who is in it) before the demo.
- Phone (500 px, Chrome's minimum window): hero CTAs stack full width; demo is long.

## Before screenshots
`discovery/before-2026-12-12/`: 1440x757 (`1440-*`), 768x877 (`768-0-hero.jpg`), 500x669 (`500-*`, Chrome cannot go narrower; run 1's `before/landing-375.png` covers 375).
