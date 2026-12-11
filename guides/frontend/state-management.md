# State management

Every piece of state has exactly one owner. Pick it with this table; the first row that matches wins.

| The state is… | Owner | saga examples |
| --- | --- | --- |
| data the server owns | TanStack Query | patients, records, resources, workflows, requests, audit, notifications, settings, me |
| shareable or bookmarkable view state | URL search params | patient list tab, search text, page, sort |
| UI state shared by several features | zustand in `src/shared/stores` | command palette open, theme, locale |
| UI state of one feature spanning components | zustand in `features/<f>/stores` | workflow canvas selection, record side panel |
| everything else | component `useState` | an open popover, a hovered cell |

## Rules

- **Never copy server data into a store or `useState`.** Derive from the query (`select`).
- The working department is shared UI state today (`src/stores/ui.ts`, legacy); pages scope their queries to it.
- Stores are small, typed, read with selectors (`useTheme((s) => s.theme)`), one store per concern, file `*-store.ts` in new code.
- Browser storage only through `src/shared/lib` (theme, locale, department); never server data, never secrets.

Related: [data-layer](data-layer.md), [routing](routing.md), [react-and-typescript](react-and-typescript.md).
