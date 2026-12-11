---
name: saga-ui
description: The saga design system in short form: one green, red only for clinical risk, glass for floating surfaces, states, sync visibility, three languages. Use when building or reviewing any web screen.
---

# saga UI (short form)

Full rules: [ui](../../../guides/frontend/ui.md) and [`web/DESIGN.md`](../../../web/DESIGN.md) (read it before any UI change); values in `web/src/styles/tokens.css`.

- Colour only through tokens. `#00D084` is the only accent and never colours text. Red is for clinical risk (allergy, critical patient or request, blood shortage), always with an icon or label.
- White ground, Mist-bordered cards; liquid glass only on floating surfaces (nav rail, command palette, popovers, overlays).
- Every data view: skeleton, empty state, error with retry. No dead buttons: disable with a tooltip reason.
- Sync state is visible where data is shown; offline is a state, not an error.
- Languages `en`, `fr`, `ar` with key parity; logical properties so Arabic mirrors.
- Phosphor icons only; react-aria-components for interactive primitives.
