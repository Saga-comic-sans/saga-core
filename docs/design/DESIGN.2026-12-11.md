# Landing page direction: Live console

Status: **approved** by the user on 2026-12-11 ("okay go with A").
Parent authority: `web/DESIGN.md` v1.1. Every colour, type style, radius, shadow and glass recipe comes from it and from `src/styles/*.css`. This file only decides how the landing page uses that system. Where they disagree, `web/DESIGN.md` wins.

## Idea

The landing page is made of the dashboard's own parts. A visitor sees the network screen before reading a feature list, then watches one request cross the network while a link goes down. Every section is one real piece of the product, not an icon card.

## Structure

1. **Header**: logo, anchor links, Join a node, Sign in / Open SAGA (the `Button` recipe). Glass capsule once the page scrolls (it floats over content, so glass is allowed).
2. **Hero**: headline and two actions, then a full-width app frame of the network screen: glass nav rail, dark map (`.dark` scope, `--map-land` / `--map-water`), glass hospital list with status dots and mono node IDs, the selected-hospital card. Leads with the inter-hospital layer.
3. **One request, end to end** (the dealt moment, pinned on desktop): a blood transfer request from CHU Alger to CHU Oran in four states: sent, link down and queued in the outbox, link back and delivered once, accepted within the danger level's time. Steps are listed beside the scene so the story is readable without motion.
4. **What hospitals share**: a Resources table fragment (beds, O− units, ventilator) with the Shared switch.
5. **Workflows between hospitals**: a workflow fragment (trigger → form → ask hospitals → answer within 15 min → escalate).
6. **Private by design**: three mechanisms as real rows (mTLS between nodes, audit trail entry, read-only share with purpose and expiry).
7. **Closing band**: the dark map again with the CTA.
8. **Footer**.

## Rules for this page

- Light ground; the map surfaces are the only dark areas, reused from the dashboard's network screen.
- Green marks state and the primary action only; never text.
- Demo figures come from the seeded demo network (8 hospitals, CHU Alger node-03, CHU Oran node-07 · 42 ms, 18 beds free) and are labelled as the demo network.
- Headings use `text-display` (48/52) on desktop, 36/40 on phones; section titles 32/40. No all-caps eyebrows except the existing `text-label` inside product fragments, where the dashboard uses it.
- All copy in the i18n catalogues (`landing.*`, en / fr / ar), logical properties for RTL.

## Motion personality

- Calm, not energetic: this is software for night shifts.
- Subtle in the interface, expressive in exactly one moment (the request story).
- Immediate for anything the visitor does (hover, press, focus: 150–200 ms).
- Cinematic only for the story: one scroll-linked timeline, pinned on desktop, that the visitor drives.
- Minimal transitions elsewhere; one orchestrated hero entrance on load; no fade-in on every section.
- Reduced motion: every scene rests in its final, readable state; the story shows all four steps as a static list.
