# Pipeline state
Scope: rebuild the landing page (`/`) with butter.video's section structure and animation techniques, SAGA content and look (not butter's brand, copy or assets) | Mode: redesign (new direction allowed; `web/DESIGN.md` v1.1 stays the brand authority) | Started: 2026-12-12 | Updated: 2026-12-12
Previous run: `PIPELINE-STATE.2026-12-11.md` (Live console, finished). Its `DESIGN.md` stays approved until a new direction is approved here.
Platform profile: marketing-site (web, Vite 7 + React 19 + TanStack Router, Tailwind v4, GSAP 3.15 + @gsap/react already installed)
Targets: desktop first (projector), tablet, phone; Apple-targeted n; light page (dark panels via `.dark` scope); RTL/i18n en/fr/ar
Viewports: web 1440x757 (Chrome window 1440x900), 768x877, 500x669 (Chrome minimum width; 375 via run 1 shot only)
Run command / URL: `cd saga-core/web && pnpm dev` → http://localhost:3000
Branch: work must go on a new branch from master (user choice); saga-core is on `feat/assistant-web` with uncommitted assistant work. The landing feature itself is uncommitted and shares files (i18n, package.json, routes/index.tsx) with the assistant work, so no clean split exists; building in the working tree, landing files only, no git operations. Branching is left to the user.

## Phases
0 Product: done — reuse docs/product/PRODUCT.md; discovery/EXISTING-UI.2026-12-12.md; discovery/before-2026-12-12/*
1 Research: done — RESEARCH.md (butter.video breakdown, mapping, constraints); old research archived as RESEARCH.2026-12-11.md
2 Direction: done — hybrid (A nav, C hero, A ticker, B board, best of each), DESIGN.md (approved); old DESIGN/MOTION archived as *.2026-12-11.md
3 System: done (validation only) — no new tokens; web/DESIGN.md + src/styles cover every value; landing rules in DESIGN.md
3b Plan: done — not required: no new dependency (gsap installed), no architecture change; files: features/landing/components/{landing-page,sections,hero-mark}.tsx, lib/gsap.ts, i18n en/fr/ar
4 Build: done — features/landing/components/{landing-page,sections}.tsx (product-sections.tsx, section.tsx removed), lib/gsap.ts, i18n en/fr/ar (+38 keys, −16 unused)
5 Critique: done (reduced) — after shots discovery/after-2026-12-12/*; inline critique in Chrome; fixed nav un-folding at page bottom (ScrollTrigger clamps end to max scroll → plain scroll listener). Unslop Anything / Unslop UI / Impeccable polish+harden not run
6 Motion: done — MOTION.md; 12 moments implemented and verified in Chrome; reduced motion code-verified
7 QA: done — `make check` exit 0 (check-ai, check-arch, fmt-check, Go tests, web typecheck + build); console clean; narrow viewports unverified this run

### Phase 2 options
Shared by all three: butter's section order mapped to SAGA (RESEARCH.md table), boot loader as intro, collapsing two-pill nav, hospitals ticker, statement with inline UI chips, sticky media + stepped list, looping workflow-template row, trust rows, large footer. GSAP (installed) only; no new dependency.

A. **Clinical gallery** (recommended). Closest to butter. Pale page (White / Snow), headlines in Geist 600 at 64–88 px with tight tracking, every heading resolves word by word from blur and Slate to Ink as it enters. Real product fragments live in dark rounded panels (`.dark` tokens, 30 px radius) that rise and scale into place; the network demo bleeds off the right edge like butter's app screenshot. Green only on status dots, switches and the primary button. Hero object: the SAGA mark's four tiles in CSS 3D, tilting with the pointer and settling at rest. Motion personality: calm base, expressive headings; cinematic, scroll-driven; rich choreography on headings and panels, immediate on controls.
B. **Ward board**. Hospital wayfinding signage. Big Geist set like signs on Snow panels with Ink bars; statements and the hospital ticker flip in like a departure board (stepped, mechanical easing), node IDs in Geist Mono do the rolling. Panels stay light; the only dark surface is the map. Motion personality: energetic but mechanical; subtle; immediate (steps, no blur); minimal transitions plus board flips.
C. **One network, one object**. The four SAGA tiles are a persistent object that travels down the page (fixed layer, like butter's 3D canvas): they split into hospitals in the ticker, line up as workflow steps, lock together for security, assemble into the logo in the footer. Sections are quieter (light cards, word reveals only on statements). Motion personality: playful-calm; expressive; cinematic continuity; rich choreography through one object. Heaviest to build and the most fragile on phones.

## Approvals
- mode: redesign, new direction (user, 2026-12-12: "Redesign", then "New run, new direction")
- fidelity: butter structure + motion, SAGA content and look (user, 2026-12-12)
- branch: new branch from master (user, 2026-12-12)
- direction: hybrid (user, 2026-12-12: "from A take the navbar then from C take the hero then take the section under the hero of A then take this [B board] then take the best of each one for the rest ensure the smooth gsap animation")
- plan: not required (no new dependency, no architecture change)

## Skill plan
- 0: Impeccable init checklist (inline; reuse PRODUCT.md)
- 1: claude-in-chrome on butter.video (reference study); ui-ux-pro-max generator (brief); Impeccable critique/audit of current page (inline, findings in EXISTING-UI.2026-12-12.md)
- 2: frontend-design (3 directions); Taste as judge (inline)
- 3: ui-ux-pro-max `--stack react` reviewer; validation against web/DESIGN.md
- 4: project conventions + Taste build rules inside DESIGN.md; `saga-ui` project rules
- 5: Impeccable critique → Unslop Anything review → fixes → Impeccable audit → Unslop UI → polish/harden
- 6: find-animation-opportunities → animate → gsap-react / gsap-scrolltrigger / gsap-timeline / gsap-plugins (SplitText) → review-animations (manual-only, inline) → gsap-performance, animation-performance, fix-layout-shift
- 7: `pnpm build`, `pnpm typecheck`, `make check`, Chrome at fixed viewports
- Not used: DesignTaste (reference fixed by the user), Hallmark (system exists), 21st.dev / Hairline (no slot), three.js (new dependency), mobile skills (web only)

## Skill / tool log
- claude-in-chrome: invoked (butter.video at 1440; loader hidden by script to see sections; current landing before shots)
- web-fetch agent: invoked (butter.video text structure)
- ui-ux-pro-max search.py: invoked (`--design-system`, no `--persist`)
- frontend-design: invoked
- impeccable critique/audit: followed-inline (findings in EXISTING-UI.2026-12-12.md)
- design-taste-frontend: followed-inline (judge of the three directions)
- claude-artifacts: invoked (Design canvas of the three directions, private: https://claude.ai/artifact/URNMt4CF8K2nD4oAD7HWbo)

## Authority conflicts
- ui-ux-pro-max palette (cyan #0891B2), Syncopate / Space Mono, "vibrant block-based": rejected (web/DESIGN.md: one green, Geist).
- butter custom cursor: rejected (no product value, accessibility).
- butter three.js hero: rejected as a dependency (AGENTS.md rule 5); CSS 3D used instead.
- butter customer logo wall: replaced by the demo network's hospitals (no invented customers).

## Scope ledger
- web/src/features/landing/components/landing-page.tsx, sections.tsx (new), lib/gsap.ts; removed components/product-sections.tsx, components/section.tsx
- web/src/i18n/{en,fr,ar}.ts: landing.* keys only (files also hold uncommitted assistant changes, untouched)
- docs/design/DESIGN.md, MOTION.md (new; old ones archived *.2026-12-11.md), discovery/after-2026-12-12/*
- docs/design/PIPELINE-STATE.2026-12-11.md (renamed from PIPELINE-STATE.md), RESEARCH.2026-12-11.md (copy), RESEARCH.md (rewritten), discovery/EXISTING-UI.2026-12-12.md, discovery/before-2026-12-12/*

## Open items / failures
- 2026-12-12 follow-up (branch `feat/landing-page`, from origin/master 2efa6f6): 375 and 768 checked with iris element captures. Fixed: request board stacks into two-column cards on phones (was cut off by a horizontal scroll); demo map viewBox recentred on the hospitals; resource tiles two-up and smaller on phones; trust log lines stay on one line, cards three-up only at lg; footer actions stack on phones. Ported master's "Register your hospital" (/register) into hero and footer (en/fr/ar).
- Synced with master: local work backed up on `wip/landing-assistant-backup` (2e15913), replayed on `feat/landing-page` (26a5d15); master deleted the mock layer, so local edits to src/mocks, src/hooks/queries.ts and src/api/assistant.ts resolve to master's deletion. Not pushed.
- `gsap` and `@gsap/react` are new in web/package.json versus master: owner approval needed (AGENTS.md rule 5).
- fr/ar copy written by Claude: native-speaker review needed; RTL not checked visually (locale lives in localStorage only, iris cannot set it)
- `make check` Go raft tests fail with "no space left on device" (2.4 GB free); web build, typecheck, check-ai, check-arch, fmt-check pass
- Pre-existing: main bundle 1.8 MB chunk warning
