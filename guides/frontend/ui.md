# UI and design system

The design system is [`web/DESIGN.md`](../../web/DESIGN.md); token values live in `web/src/styles/tokens.css` (the code wins on drift, then fix the doc). Read it before any UI change. Do not restate its rules elsewhere.

- Colours and spacing only through tokens and token classes; no colour literals and no `dark:` colour overrides in feature `.tsx`.
- One green accent; red only for clinical risk; glass only for floating surfaces.
- Primitives live in `src/components/ui` (legacy) and `src/shared/components/ui` (new); build on react-aria-components; icons from `@phosphor-icons/react` only.
- Every data view has loading, empty and error-with-retry states; unavailable actions are disabled with a reason (no dead buttons).
- Sync state is visible where data is shown.

Related: [accessibility-and-performance](accessibility-and-performance.md), [i18n](i18n.md). Community depth: skills `web-design-guidelines`, `frontend-design`, `tailwind-design-system`.
