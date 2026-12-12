# Motion: landing page, run 2 (gallery hybrid)

Personality (DESIGN.md): calm base, expressive headings; scroll-driven for the statement and footer mark; immediate for input; rich choreography only in the hero tiles and the board.
Tool: GSAP 3.15 (already installed) with ScrollTrigger and SplitText, through `useGSAP` (scoped, auto-reverted). Helpers in `features/landing/lib/gsap.ts`.

## Language

| Token | Value | Use |
|---|---|---|
| Enter ease | `expo.out` (`EASE_OUT`) | Reveals, tiles, panels |
| Flip ease | `power3.out`, `back.out(1.6)` for state cells | Board |
| Scrub smoothing | 0.6–0.8 s | Statement, demo frame, footer mark |
| Input | 150–200 ms CSS transitions | Links, buttons, switches |
| Loops | 45 s (hospitals), 55 s (templates), linear | Marquees |

Only `transform`, `opacity` and `filter` animate (plus `clip-path` for typing and `grid-template-columns` for the nav fold, both on small elements).

## Moments

| # | Moment | Trigger | Behaviour | Reduced motion |
|---|---|---|---|---|
| 1 | Nav fold | scroll past hero | links fold into the mark pill (grid 1fr→0fr, 500 ms); "Show links" button unfolds them; folded links are `inert`; pills turn glass after 8 px | instant (CSS transition only) |
| 2 | Hero tiles | load | four mark tiles fly in from scattered positions, green (local) tile first, 1.4 s, stagger 0.12 | at rest, assembled |
| 3 | Hero tilt | pointer move (fine pointers) | mark leans ±18° / ±14° via `quickTo`, returns on leave | off |
| 4 | Heading reveal | load (hero) / enter 85 % (all section headings) | SplitText words from blur 12 px, opacity 0.08, y 35 % → sharp, 1.1 s, stagger 0.06, once | static text |
| 5 | Hospitals ticker | always (paused off-screen) | endless row, eases to a stop on hover and focus | static wrapped list, no duplicate |
| 6 | Request board | enter 75 % | rows flip down cell by cell (rotateX −90°→0), then the State cells flip up one by one | static |
| 7 | Statement | scroll (scrub) | words and inline chips resolve from blur 8 px / opacity 0.12 as the paragraph crosses the viewport | static |
| 8 | Demo frame | scroll (scrub) | frame scales 0.92→1 and rises 40 px | static |
| 9 | Shared panel | enter | panel rises and scales in, tiles stagger, free resources switch on one by one, count rolls | three already on |
| 10 | Template gallery | always (paused off-screen) | slow loop, pause on hover and focus | static wrapped |
| 11 | Trust log lines | enter 85 % | typed in by clip-path steps; caret blinks (`animate-caret`) | full lines, no caret |
| 12 | Footer mark | scroll (scrub) | the four tiles gather into the mark as the footer enters; reverses on the way back | assembled |

Kept from the live demo (unchanged): entrance, guided story, ambient traffic, request packet.

## Rejected

- Smooth-scroll library (Lenis): native scroll is fine and avoids scroll hijacking; no new dependency.
- Custom cursor, three.js hero: see RESEARCH.md.
- Fade-up on every section: only headings and the named moments move.

## Verified (Chrome, 1680x962 actual window; resize to narrower widths was ignored by the browser this run)

Hero tiles assemble; headings reveal; ticker loops; board rows and states flip; statement scrubs; demo works; switches turn on and count rolls; templates loop; log lines type; footer mark gathers; nav folds past the hero, stays folded at the very bottom, "Show links" unfolds and folded links are inert; no console errors after a fresh load and full scroll.
Reduced motion: code-verified (every effect returns early under `prefers-reduced-motion`; CSS `motion-reduce:` variants for marquees and caret), not emulated.
