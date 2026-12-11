# Naming and style

| Thing | Rule | Example |
| --- | --- | --- |
| Files | kebab-case, `.ts` or `.tsx` (**checked**) | `patients-table.tsx`, `api-client.ts` |
| Components | exported PascalCase function, one main component per file | `PatientsTable` |
| Hook files | `use-<name>.ts` exporting `useName` (**checked** in `hooks/`) | `use-now.ts` |
| Store files | `<name>-store.ts` exporting `use<Name>Store` (**checked** in `stores/` of new code) | `selection-store.ts` |
| Props | `<Component>Props` interface | `PatientsTableProps` |
| Handlers | `onX` props, `handleX` functions | `onSelect`, `handleSelect` |
| Booleans | `is`/`has`/`can` prefix | `isOffline` |
| Query options / hooks | `xQueryOptions` / `useX`; mutations `use<Verb><Noun>` | `patientsListOptions`, `useCreatePatient` |
| Mappers | `to<UiType>` | `toPatientPage` |
| Catalogue keys | `<feature>.<area>.<name>` | `patients.table.empty` |

- Existing files use double quotes and semicolons; keep the style of the file you edit. A formatter is proposed as an issue.
- `import type` for types; imports grouped: external, `@/shared`, the feature's own relative imports.
- No default exports outside route files and configs. Comments explain why. A `TODO` names its issue number.

Related: [react-and-typescript](react-and-typescript.md), [i18n](i18n.md).
