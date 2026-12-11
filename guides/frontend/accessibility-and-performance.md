# Accessibility and performance

- Interactive controls are keyboard operable with a visible focus ring; build on react-aria-components for menus, dialogs, tables, comboboxes.
- Every control has an accessible name; icon-only buttons have a label; status is never colour only (dot plus label, see `web/DESIGN.md`).
- Respect `prefers-reduced-motion`; motion has a reason ([ui](ui.md)).
- Contrast meets WCAG AA (measured values in `web/DESIGN.md`).
- Routes are code-split by the router plugin; heavy libraries (map, flow canvas, rich-text editor) load with their route.
- Lists that can exceed a screen are paginated or virtualised; images and fonts are sized to avoid layout shift.
- No secrets or patient data in the bundle, logs, URLs or analytics.

Related: [ui](ui.md), [react-and-typescript](react-and-typescript.md). Community depth: skills `accessibility`, `web-design-guidelines`.
