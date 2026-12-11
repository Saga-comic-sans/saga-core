---
name: SAGA
version: 1.1
description: >-
  Design system for SAGA, a distributed, local-first hospital management system.
  White ground, one green accent, Ink text, 30 px cards that share the curve of the
  nav rail, liquid glass only on floating surfaces, Geist + Geist Mono, Phosphor icons.
  Token values live in src/styles/tokens.css (the code wins on drift).
---

# SAGA design system

SAGA runs one node per hospital. The interface has to be calm enough for a
night shift and precise enough for a medication list. Everything below serves
that: few colours, clear hierarchy, numbers that line up, and nothing that
moves without a reason.

Source of truth: the Figma file *saga-devfest* (pages **visual identity**,
**components**, **ui**). When code and this file disagree, fix this file.

## 1. Principles

1. **One green.** `#00D084` is the only accent. No tints, no darker greens, never
   green text. Text stays Ink; green carries Ink labels.
2. **Red means a patient is at risk.** Alert red is reserved for allergies,
   critical patients, critical requests and blood shortage. Never decoration,
   never a brand colour, always with an icon or a label.
3. **White ground, quiet surfaces.** The app background is white. Cards are white
   with a 1 px Mist border; muted surfaces (table headers, canvases) are Snow.
4. **Glass floats.** Liquid glass is only for things that float above content:
   the nav rail, the command palette, popovers, map and canvas overlays.
5. **Local first, visibly.** Sync state is always shown where data is shown
   ("Saved on node-03 · synced 3 s ago"). Offline is a state, not an error.
6. **No dead ends.** Every list has loading, empty and error states. Anything
   unavailable is disabled with a reason.

## 2. Colour

| Token | Light | Dark | Role |
|---|---|---|---|
| `--background` | `#FFFFFF` | `#16181F` | App ground |
| `--foreground` | `#16181F` Ink | `#F8F8F8` | Text, icons |
| `--card` | `#FFFFFF` | `#1E2028` | Cards, sheets |
| `--popover` | `#FFFFFF` | `#23252D` | Menus, popovers |
| `--muted` | `#F8F8F8` Snow | `#23252D` | Table headers, canvases, paper area |
| `--subtle` | `#F3F4F4` | `#2F3032` | Segmented tracks, neutral chips, selected rows |
| `--muted-foreground` | `#2F3032` Graphite | `#D8D8D8` | Secondary text |
| `--faint-foreground` | `#707072` Slate | `#A3A3A5` | Captions, metadata, axis labels |
| `--border` | `#E4E4E4` Mist | `#2F3032` | Card borders, dividers |
| `--separator` | `#EEEFEF` | `#2F3032` | Row dividers inside cards |
| `--input` | `#D8D8D8` | `#3A3C42` | Input and checkbox borders, neutral bars |
| `--ring` | `#16181F` | `#F8F8F8` | Focus ring |
| `--primary` | `#00D084` Green | `#00D084` | Primary action, active and healthy states |
| `--primary-foreground` | `#16181F` | `#16181F` | Text and icons on green |
| `--alert` | `#C10007` | `#FF6467` | Clinical alerts only |
| `--alert-soft` | `#FFF4F4` | `#3A1E20` | Alert backgrounds |
| `--destructive` | `#D92D20` | `#FF6467` | Destructive buttons |

### Contrast (measured)

| Pair | Ratio | Use |
|---|---|---|
| Ink on White | 17.7:1 | Body text, titles, values |
| Ink on Snow | 16.7:1 | Table headers, canvases |
| Graphite on White | 13.2:1 | Secondary text |
| Ink on Green | 8.7:1 | Primary buttons, green chips, selected counts |
| Slate on White | 4.9:1 | Captions, metadata (AA) |
| Mist on White | 1.3:1 | Borders only, never text |
| White on Green | 2.0:1 | **Never** |

### Status

| State | Mark | Examples |
|---|---|---|
| Healthy or active | Green dot | Online hospital, available bed, admitted, accepted |
| Needs attention | Ink dot | Observation, maintenance, syncing, high danger |
| Neutral or finished | Slate dot | Outpatient, discharged, reserved, low danger |
| Clinical risk | Red dot + icon | Critical, allergy, blood shortage |

Status is a dot plus a label (`<StatusDot tone="good">Online</StatusDot>`), never
colour alone and never a filled rainbow chip.

## 3. Type

Geist for everything people read; Geist Mono for everything a system generates
(MRN, node IDs, timestamps, doses, lab values). Weights 400, 500, 600 only.

| Utility | Size / line | Weight | Use |
|---|---|---|---|
| `text-metric` | 30 / 36 | 600 | KPI values |
| `text-page-title` | 20 / 28 | 600 | Page header title |
| `text-section` | 16 / 24 | 600 | Card titles |
| `text-body` | 14 / 20 | 400 | Default text |
| `text-body-strong` | 14 / 20 | 500 | Names, labels, values in rows |
| `text-meta` | 12 / 16 | 400 | Captions and metadata (Slate) |
| `text-chip` | 12 / 16 | 500 | Chips, counts, tabs |
| `text-mono` | 13 / 18 | 400 mono | MRN, IDs, timestamps |
| `text-label` | 11 / 16 | 500 mono, caps | Section labels inside documents |

## 4. Shape and depth

| Radius | Value | Use |
|---|---|---|
| `rounded-card` | 30 px | Cards, tables, panels. Same curve as the 60 px nav capsule |
| `rounded-panel` | 10 px | Flow nodes, tooltips, paper, inner panels |
| `rounded-control` | 6 px | Buttons, inputs, selects, menus |
| `rounded-full` | pill | Chips, counts, switches, avatars, nav rail |

Shadows: `shadow-island` under cards, `shadow-field` under controls,
`shadow-modal` under dialogs. Every surface also has a 1 px `border`.

## 5. Liquid glass

Inspired by liquidglass.dev. `.glass` = tint + backdrop blur (16 px) + saturation
(1.6) + a 1 px rim + an inner specular highlight. `.glass-strong` raises the tint
for surfaces people read.

| Class | Tint (light) | Use |
|---|---|---|
| `glass` | white 60 % | Nav rail, map controls, tool docks |
| `glass-strong` | white 82 % | Command palette, popovers, map and canvas panels |

Never on cards, tables or text blocks that sit on the page: glass needs content
behind it.

## 6. Layout

- **Shell:** floating glass nav rail (60 px capsule, 24 px from the edges), main
  column with the page header (title · ⌘K search · department switcher ·
  notifications) and a hairline divider.
- **Grid:** 24 px page padding, 16 px gaps between cards, 20–24 px card padding.
- **Department switcher** in the header re-scopes every page's data.
- Tables live in cards: tabs on top, Snow header row, 52–56 px rows, footer with
  count and pagination.

## 7. Components

Implemented in `src/components/ui` (Board UI recipes on SAGA tokens, built on
`react-aria-components` for keyboard and screen-reader support).

| Component | Notes |
|---|---|
| `Button` | `primary` (green, Ink label), `outline` (white + border + field shadow), `ghost`, `secondary`, `destructive`; sizes `sm` 32 px, `md` 36 px |
| `IconButton` | Square ghost/outline button, always with an `aria-label` |
| `Chip` | `neutral`, `green` (solid green, Ink text), `alert` (soft red) |
| `StatusDot` | `good`, `attention`, `neutral`, `critical` |
| `Avatar` | Initials on `--subtle`, or solid green; sizes 20/24/32/40 |
| `Kbd` | Shortcut hint |
| `Input`, `SearchField`, `Select`, `Textarea` | 36 px, 6 px radius, Mist/Input border, field shadow |
| `Checkbox`, `Switch` | Green when on, Ink check |
| `Tabs` | Underline tabs with count pills (selected count is green with Ink text) |
| `SegmentedControl` | Snow track, white thumb |
| `Tooltip`, `Popover`, `Menu`, `Dialog`, `Drawer` | Glass-strong surfaces, 10 px radius for menus |
| `CommandPalette` | ⌘K, grouped results across patients, records, network, actions |
| `Skeleton`, `Spinner`, `Meter`, `Progress` | Loading and levels |
| `Card` | 30 px radius, border, island shadow |

## 8. Motion and loading

- **Boot loader:** the SAGA mark assembles from four scattered tiles, the local
  (green) tile lands first, then the logo settles and a sync pulse runs. Same
  choreography as the Figma *logo animation* page.
- **Route and data loading:** skeletons that match the final layout; the mark
  loader only for full-page waits.
- Durations 150–300 ms, ease-out for enter, ease-in for exit. Respect
  `prefers-reduced-motion` (no scatter, no pulse).

## 9. Data visualisation

- Green highlights one thing per chart (current month, selected stage, median);
  everything else is Mist/Input grey or Ink.
- One y-axis per chart. Never a dual-axis combo.
- Every green mark has a visible value label or tooltip (green is 2:1 on white).
- Sequential scales are a single neutral ramp (Snow → Ink).

## 10. Voice

Short, clinical, specific. "Saved on node-03 · synced 3 s ago", not "All good!".
Numbers with units, dates as "2 Dec 2026", times in 24 h. Doctors as
"Dr. Y. Haddad".

## 11. Accessibility

- Text contrast ≥ 4.5:1 (Slate on white is the floor). Never text in green.
- Focus is always visible: 2 px Ink ring with 2 px offset.
- Status never by colour alone. Charts have a table or tooltip equivalent.
- Hit targets ≥ 32 px; keyboard paths for every action (⌘K reaches everything).
