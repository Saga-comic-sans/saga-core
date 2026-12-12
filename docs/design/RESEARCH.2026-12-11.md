# Research: landing page redesign

Mode `--redesign`. The design system is fixed (`web/DESIGN.md` v1.1, level 1–2). Research only proposes how the landing page uses it.

## 1. Critique of the current landing (Impeccable `critique` + `audit`)

⚠️ DEGRADED: single-context (sub-agents not spawned without an explicit user request). Assessment B = `impeccable detect` on source and URL: no findings.

| Heuristic | Score 0–4 | Note |
|---|---|---|
| Visibility of system status | 1 | The product's whole point (online / syncing / offline, queued requests) is invisible on the page. |
| Match with the real world | 2 | Copy is clinical and good; visuals are abstract dots. |
| Consistency and standards | 1 | Does not share the dashboard's shell, glass, status dots, mono IDs or `Button`. |
| Aesthetic and minimalist design | 2 | Calm, but template: split hero + stats band + 6 equal cards + 3 steps. |
| Recognition over recall | 3 | Clear nav and actions. |
| Flexibility | 3 | Signed-in users get "Open SAGA". |

Audit (technical): a11y 3 (landmarks, aria-label on nav, decorative SVG `aria-hidden`; no skip link; header has no nav below `md`); performance 3 (no images, logo animation via motion); theming 3 (tokens throughout, `text-[52px]` literals); responsive 2 (hero visual clips at 375, CTA wraps at 768); anti-patterns 2 (icon-tile card grid, stats band).

Priority issues:
1. [P1] The page does not show the product or its core idea (inter-hospital requests that survive outages).
2. [P1] Visual language diverges from the dashboard.
3. [P2] Responsive defects in the hero visual and dark band.
4. [P2] Feature grid is the generic six-card pattern and leads with in-hospital features.
5. [P3] Buttons do not use the `Button` component; no skip link.

## 2. Structured research (ui-ux-pro-max, level 6)

`search.py "healthcare infrastructure B2B network SaaS landing calm clinical" --design-system -p SAGA` (run without `--persist`, so no `design-system/` folder was written).

- Proposed: hero-centric B2B pattern, cyan + health green palette, Plus Jakarta Sans, scroll reveals, CTA glow.
- Taken: hero-centric, product shown in the hero, hover transitions 150–300 ms, reduced motion, test at 375 / 768 / 1024 / 1440.
- Rejected (authority conflict): cyan palette and Plus Jakarta Sans (DESIGN.md fixes one green and Geist); CTA glow/pulse (DESIGN.md: nothing moves without a reason).

## 3. Taste rules used as judge (design-taste-frontend, level 6)

Kind: **software**. Applicable, non-conflicting rules:
- The product's own UI as live HTML showing what it works on, in one app frame, not a generic dashboard or only fragments.
- Hero alone on the first screen; one section per screen at 1440×900.
- No fade-in on every section, no parallax on text, no scroll-jacking. Scroll-linked motion only for one or two dealt moments inside their own section.
- Hero enters once on load; buttons step on hover and press on click; linked cards lift 2 px.
- No invented figures. Seeded demo values are labelled as the demo network.
- Rejected: real photographs and full-colour third-party icons (DESIGN.md: Phosphor, no decoration), shader grounds (DESIGN.md: quiet surfaces).

## 4. Product category patterns

- Infrastructure / network products (status pages, CDN and sync tools) explain themselves with a live topology and a single event travelling through it.
- Healthcare B2B: calm, factual, trust signals as concrete mechanisms (mTLS, audit, expiry), not badges.
- The strongest proof SAGA has: a request launched while a link is down, queued in the outbox, delivered when the link returns, answered within the danger level's time.

## 5. Platform conventions

Web marketing page, desktop first (projector at DevFest), phones and tablets supported.
Required: keyboard access, visible focus (2 px Ink ring), hit targets ≥ 32 px (44 px on phones for primary actions), `prefers-reduced-motion`, no horizontal scroll at 320 px.
Optional: sticky header, anchor navigation.

## 6. Accessibility constraints

From DESIGN.md §11: text ≥ 4.5:1, never text in green, status never by colour alone, focus always visible. Animated content must rest in its final, readable state under reduced motion; nothing stays hidden.

## 7. Open questions

- Translate the landing (fr / ar, RTL)? Not requested.
