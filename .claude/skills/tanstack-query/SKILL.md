---
name: tanstack-query
description: The saga web data layer: the five api files per feature, one typed client, hierarchical keys, loaders that prefetch, invalidation, optimistic updates. Use when adding or changing server data in a web feature.
---

# Data layer (short form)

Full rules: [data-layer](../../../guides/frontend/data-layer.md), [state-management](../../../guides/frontend/state-management.md).

- Each feature has `api/keys.ts`, `service.ts` (the only caller of the client), `mappers.ts` (schema type to UI type), `queries.ts` (`xQueryOptions` and `useX`), `mutations.ts` (`useVerbNoun` with invalidation).
- Route loaders call `queryClient.ensureQueryData(xQueryOptions(…))`; components read with `useQuery`. No fetching in effects.
- Keys come from `keys.ts`, hierarchical; invalidate the feature's `all` key plus every key that shows the same data.
- Optimistic updates only for instant controls, with snapshot and rollback.
- Server data is never copied into a store or `useState`; derive with `select`.
- Until the typed client lands, features keep using the legacy `src/api` mock layer; do not add new files there.

```ts
export const patientsListOptions = (query: PatientQuery) =>
  queryOptions({ queryKey: patientsKeys.list(query), queryFn: () => patientsService.list(query), select: toPatientPage });
```

Community depth: `tanstack-query-best-practices`.
