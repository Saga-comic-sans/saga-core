# Research: landing page, run 2 (butter.video structure and motion)

Run: 2026-12-12. Previous run's research: `RESEARCH.2026-12-11.md` (still valid for product facts).
Research proposes; it never becomes the system. `web/DESIGN.md` v1.1 stays the brand authority (one green, Ink, white ground, Geist + Geist Mono, 30 px cards, Phosphor).

## Sources

1. **butter.video** (reference named by the user), read 2026-12-12 in Chrome at 1440x757 and from its HTML. Next.js app with styled-components; GSAP SplitText (274 references in the HTML), a fixed react-three-fiber canvas (`R3FWrapper`) behind the page, a custom cursor, an intro loader. Fonts: DieGrotesk (display), ABCDiatype (text), a mono for small labels.
2. **Current SAGA landing** (Live console, revision 2): screenshots in `discovery/before-2026-12-12/`.
3. **ui-ux-pro-max** generator, query "healthcare infrastructure network SaaS landing page scroll storytelling kinetic typography": pattern "Scroll-triggered storytelling" (hook, chapters, climax CTA). Its palette (cyan #0891B2), fonts (Syncopate / Space Mono) and "vibrant block-based" style are rejected: level 6 under `web/DESIGN.md`.

## butter.video, section by section (structure we copy, not brand or copy)

| # | Section | Layout | Motion |
|---|---|---|---|
| 0 | Intro loader | Full-screen pale grey, one line of text | Loader fades, a mask transition reveals the page |
| 1 | Nav | Two floating pills: logo + links (left), Login + primary (right) | On scroll the links fold into the logo pill, leaving logo + "⋮" |
| 2 | Hero | Huge centred headline, one-line sub, one CTA; a 3D object hangs above the headline | Headline letters/words resolve from blur and low opacity; 3D object reacts to pointer |
| 3 | Logo ticker | One label + a row of grey wordmarks | Infinite horizontal marquee |
| 4 | Statement | Very large sentence with small inline images between words, then a wide dark rounded "timeline" panel with tiles | Words reveal one by one (blur → sharp, faint → ink) as you scroll; panel tiles land in sequence |
| 5 | Story 1 | Mono eyebrow + large heading on the left; tall dark panel (library grid of 4 effect tiles) on the right | Heading word reveal; panel slides up; tiles animate inside |
| 6 | Story 2 | Dark panel (editor controls) left; heading with inline control icons right | Same word reveal; controls animate (dial, slider) |
| 7 | Story 3 | Heading left with per-word colour; big app screenshot bleeding off the right edge | Word colour sweep; screenshot slides in from the edge |
| 8 | Feature cards | Eyebrow, heading, "View all" button; row of tall cards (Import, Edit, Enhance, Ship) | Cards rise in a stagger; images inside animate |
| 9 | Create in 3 ways | Sticky media left; list of three large words right (Remix, Describe, Code) with body under the active one | Scroll drives the active item; inactive items are faint; media swaps |
| 10 | Template gallery | Centred eyebrow + heading; wide grey panel with a looping row of cards | Word reveal on heading; carousel loops |
| 11–13 | Feature rows | Alternating media/text rows | Word reveal; media slides |
| 14 | Showcase | Three creator entries | Hover reveals |
| 15 | Footer | Large grey footer, link columns | none |

**Signature moves** (what makes it feel like butter): (a) every heading resolves word by word from blur and faint grey to ink; (b) dark rounded media panels sitting on a pale page; (c) sentences that carry small inline images; (d) mono eyebrows in sentence case; (e) a sticky media + stepped list; (f) the collapsing two-pill nav; (g) loops (ticker, gallery); (h) generous vertical space, about one idea per screen.

## Mapping to SAGA (facts available, nothing invented)

| butter | SAGA equivalent | Source |
|---|---|---|
| Logo ticker of customers | The 8 hospitals of the demo network as node chips (name, node ID, status dot), labelled as the demo network | seeded demo network |
| Statement with inline images | One sentence on SAGA with inline real UI chips (status dot, node ID, "Queued · 1") | existing copy and components |
| Library of blocks | Shared resources: bed, O− blood, ventilator, transfer, as tiles in a dark panel | `landing.share.*` |
| Editor controls | Workflow builder: who launches, form, who is asked, deadline, escalation | `landing.flow.*` |
| App screenshot off the edge | The live network demo (existing `NetworkDemo`) | `network-demo.tsx` |
| Feature cards (Import, Edit, Enhance, Ship) | Admit, Share, Transfer, Audit | PRD surfaces |
| Create in 3 ways | One request in three states: sent, link down and queued, delivered once | `landing.story.*` |
| Template gallery | Workflow templates (WF-004 Blood transfer, WF-016 Maternal or newborn transfer, …) | PRD workflow list |
| Feature rows | Trust: mTLS, audit trail, expiring shares | `landing.trust.*` |
| Intro loader | Existing SAGA boot loader (four tiles assemble) | `web/DESIGN.md` §8 |

## Platform conventions

Web marketing page. Required: keyboard path through every link and control, visible focus (2 px Ink ring), `prefers-reduced-motion` gives a static readable page, text contrast ≥ 4.5:1 at rest (the faint pre-reveal word colour is a transition state, never the resting state), no scroll hijacking (no smooth-scroll library; native scroll + ScrollTrigger). Optional: custom cursor (rejected below), 3D canvas.

## Accessibility constraints

- Word reveals must not leave text faint if JS fails or for reduced motion: final state is Ink.
- Split text keeps an accessible name (SplitText `aria` handling or `aria-label` on the heading).
- Marquees pause on hover and focus, and stop under reduced motion.
- Sticky stepped list must be readable as a plain list without scroll.

## Options where sources disagree

- **3D hero object**: butter uses three.js. SAGA has no 3D dependency and `AGENTS.md` rule 5 forbids new ones without the owner. Options: CSS 3D / SVG version of the SAGA mark tiles (no dependency) or a flat hero.
- **Custom cursor**: butter has one. Rejected: no product value, hurts accessibility.
- **Display face**: butter uses a grotesk display face. `web/DESIGN.md` fixes Geist 400/500/600; large Geist 600 with tight tracking is the equivalent.
- **Dark panels**: butter's are near-black. SAGA has dark tokens (`--background` dark `#16181F`, map surfaces); use the `.dark` scope, not a new black.
- **Logo wall**: SAGA has no customers to show. Use the demo network's hospitals, labelled.

## Open questions

- Should copy stay English only on the landing, or keep en/fr/ar (the previous run shipped all three)? Default: keep all three.
