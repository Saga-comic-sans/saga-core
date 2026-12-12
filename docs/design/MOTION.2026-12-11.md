# Landing page motion

Built from the motion personality in `docs/design/DESIGN.md`: calm, subtle in the interface, one cinematic moment, immediate responses. GSAP 3.15 (+ `@gsap/react`, ScrollTrigger, MotionPathPlugin) is loaded only in the landing route chunk. CSS and the existing `motion.css` utilities handle everything that is not a timeline.

## Language

| Token | Value | Use |
|---|---|---|
| Ease out | `expo.out` (≈ `--ease-out-soft`, `cubic-bezier(0.16, 1, 0.3, 1)`) | entrances |
| Ease in-out | `power3.inOut` (≈ `--ease-in-out-soft`) | the request story, link drawing |
| Spring accent | `back.out(2–2.2)` | pins and markers appearing only |
| Response | 150–200 ms | hover, press, switches, step indicator |
| State | 300 ms | header capsule |
| Story segment | 0.8–1.2 s | one step of the request |

Choreography: copy first, then the frame, then its contents in reading order (list → links → pins → labels → card). Stagger 35–70 ms. Nothing moves because the page scrolled except inside the story section.

## Implemented and verified

| # | Moment | Trigger | Purpose | Spec | Verified |
|---|---|---|---|---|---|
| 1 | Hero entrance | load, once | explanation | copy y 14 → 0, stagger 70 ms, 0.7 s; frame y 28 → 0, 0.9 s at 0.18 s; list rows x −8 → 0, stagger 35 ms; solid links draw (dashoffset 1 → 0, 0.9 s); dashed links fade; pins scale 0 → 1 `back.out(2.2)`; Oran card y 10 → 0. Ends ≈ 1.6 s | Chrome: end state opacity 1 on all copy, frame and card; pin transforms keep their SVG translate |
| 2 | One request, end to end | step enters 55 % of the viewport, or the step is pressed | explanation | Paused timeline with labels s0–s3, `tweenTo` the step's label: packet travels Alger → Oran along the arc (MotionPath); link dims and dashes, break marker pops, packet returns to the outbox (Queued · 1); link restores, packet delivers; ack ring at Oran. Request chip and outbox chip change with the step (`animate-fade-in`) | Chrome: steps 1, 2, 4 reached by scrolling; interrupted (press step 4 then step 2 after 250 ms) lands on step 2 with the break marker shown and "Queued · 1" |
| 3 | Header capsule | scroll past 8 px | state indication | transparent → `.glass` capsule, 300 ms CSS transition | Chrome: `is-floating` class present after scrolling |
| 4 | In-page anchors glide | click a `#` link | spatial continuity | `scrollIntoView({ behavior: "smooth" })`, hash pushed for back/forward; skip link keeps native focus behaviour | code-verified (background automation tab jumps instantly; reduced motion was off) |
| 5 | Live sync pulse | always, in the frame header | state | existing `animate-sync-pulse` utility | code-verified; global reduced-motion rule limits it to one iteration |
| 6 | Shared count tick | toggle a Shared switch | feedback | count text re-keys with `animate-fade-in` 200 ms; switch thumb uses the `Switch` component's 200 ms transition | Chrome: toggling Bed 04 changed "2 offered" to "3 offered to the network" |
| 7 | Press and hover | pointer | feedback | links styled as buttons: `active:scale-[0.98]`, primary gains `shadow-island`; workflow nodes lift 2 px with island shadow | code-verified |

## Kept static (rejected at the gate)

- Section fade-ins and parallax: decoration, banned by the Taste rules and DESIGN.md.
- Animated counters: no stats band any more; numbers are read, not watched.
- Workflow connectors pulsing and the closing-band map: nothing to explain there; looping motion on a calm page adds noise.
- The trust rows: content to read.

## Reduced motion

`gsap.matchMedia()` runs the hero entrance only under `(prefers-reduced-motion: no-preference)`, so with reduced motion everything renders in its final state. The story timeline runs at `timeScale(1000)`, so each step shows its state instantly and nothing travels. The steps are a plain ordered list that reads without motion. CSS animations fall under the existing global rule in `motion.css`. Status: **code-verified, not emulated** (no reduced-motion emulation was available in the tools used).

## Performance

Only transform, opacity, stroke-dashoffset and SVG attributes animate. No layout properties. All ScrollTriggers are created inside `useGSAP` contexts and revert on unmount. GSAP is in `dist/assets/routes-*.js` (214 kB raw, shared with the landing route), not in the main bundle.

## Revision 2 (2026-12-12): interactive hero, one map, richer choreography

Feedback: duplicated components, too much white space, inconsistent sections, static hero, motion not interesting enough.

What changed
- The separate request story (sticky scene, map drawn twice) and the closing-band map are gone. One map now, inside the hero screen (`network-demo.tsx`), which is a working demo: search, All/Online/Issues filter, select by list or pin, a link switch per hospital, Send request.
- The request lifecycle is a reducer (`hooks/use-request-demo.ts`): idle, sending, queued, accepted. Restoring a cut link flushes the outbox. A four-step strip under the screen follows the phase.
- The screen uses the dashboard's own primitives: `SearchField`, `SegmentedControl`, `Switch`, `Button`, `Chip`, `Card`, `StatusDot`.
- One `Section` wrapper (hairline, sticky heading and 16/24 lede on the start column, fragment beside it) for Share, Workflows and Security. Section padding is 64/80 px; the CTA band no longer has its own map or hairline.

Motion inventory (all GSAP, all skipped under reduced motion, which shows final states)

| Moment | Trigger | Motion |
|---|---|---|
| Headline | load | SplitText words rise out of line masks, 45 ms stagger, expo.out 0.9 s; re-split per locale |
| Screen settle | scroll (scrub 0.5) | scale 0.94 to 1 while the screen moves from 95% to 30% of the viewport |
| Screen entrance | load | rows stagger in, solid links draw from this node, dashed links fade, pins pop back.out(2.2), card settles |
| Guided story | first view, once | autoplay: send to Oran, link cut, send queues, link back, delivered, accepted; cancelled by any pointer or key input; "Replay the story" restarts it |
| Packet | request phase | motionPath along the arc, 1.2 s power2.inOut; when queued it starts out, turns back and shrinks into the outbox, which bumps |
| Acknowledge | accepted | double ring pulse at the target, a reply dot travels back, the status chip pops |
| Selection / outage | state change | ring scales in on the new pin, card body cross-fades 250 ms, break marker pops back.out(2.5) |
| Sync traffic | ambient | a dot travels each live link at random intervals; paused while the screen is off-screen; rebuilt when links change |
| Share | first view, once | the three free resources switch on one by one; the offered count rolls to its new value |
| Workflow | scroll (scrub 0.6) | the rail fills and each step lights green as the fill reaches it |
| Audit lines | first view, once | typewriter by stepped clip-path (RTL-aware); React still owns the text, so screen readers get the full line |

Kept static: the section headings and ledes, the nav, the footer.
