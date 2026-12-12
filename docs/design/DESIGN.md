# Landing page direction: Gallery hybrid (run 2)

Status: **approved** by the user on 2026-12-12: "from A take the navbar then from C take the hero then take the section under the hero of A then take this [the request board of B] then take the best of each one for the rest, ensure the smooth gsap animation".
Canvas of the three options: https://claude.ai/artifact/URNMt4CF8K2nD4oAD7HWbo. Previous direction: `DESIGN.2026-12-11.md` (Live console).
Parent authority: `web/DESIGN.md` v1.1. Every colour, type style, radius, shadow and glass recipe comes from it and `src/styles/*.css`. Where they disagree, `web/DESIGN.md` wins.

## Idea

butter.video's rhythm (one idea per screen, headings that resolve word by word, dark panels on a pale page, loops) told with SAGA's own parts.

## Structure

1. **Nav (A)**: two pills. Start pill: SAGA mark + anchor links. End pill: Join a node + primary action. After the hero scrolls away the links fold into the mark pill, leaving a "more" button that unfolds them again. Pills turn to glass once they float over content.
2. **Hero (C)**: the four tiles of the SAGA mark fly in from scattered positions and lock into the mark; at rest they tilt gently with the pointer (desktop). Headline resolves word by word from blur. Lede, two actions.
3. **Hospitals ticker (A)**: "Hospitals in the demo network", an endless row of node chips (status dot, name, node ID).
4. **Request board (B)**: "Requests between hospitals", a dark board (Time, From, To, Request, State); rows flip in like a departure board, states change in sequence.
5. **Statement (A)**: one large sentence with inline UI chips (node ID, beds free, queued). Words resolve as the visitor scrolls.
6. **Live demo**: the existing interactive network screen, settling into place on scroll.
7. **Shared resources (A)**: heading beside a dark panel of resource tiles, each with a working Shared switch.
8. **Workflow templates (A)**: centred heading, Snow panel with a looping row of workflow templates.
9. **Trust (B)**: three cards with an Ink title bar and a log line that types in.
10. **Footer (C + A)**: large Snow footer; the tiles assemble into the mark as it enters; closing headline, actions, tagline.

## Rules for this page

- Light ground. Dark surfaces only for the board, the resource panel and the demo map, via the `.dark` token scope (no colour literals).
- Green marks state and the primary action; never text.
- Demo data from `lib/demo-network.ts` and the PRD workflow list, labelled as the demo network. No invented customers or metrics.
- Headings: hero 72–88 px desktop / 40 px phone, section 48–56 px / 32 px, Geist 600, tight tracking. Small labels in Geist Mono, sentence case.
- All copy in `landing.*` (en / fr / ar); logical properties for RTL.

## Motion personality

- Calm base, expressive headings: every heading resolves from blur and faint to Ink once.
- Cinematic and scroll-driven for the statement and the footer mark; immediate (150–200 ms) for anything the visitor does.
- Rich choreography only in the hero (tiles) and the board (flips); loops (ticker, templates) are slow and pause on hover and focus.
- Reduced motion: everything rests in its final readable state; loops stop and wrap.
