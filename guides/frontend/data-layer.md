# Data layer

Server data is fetched and cached by **TanStack Query** through **one typed API client**. Each feature owns five files under `api/`,
created by the generator. Types come from `@/shared/api/schema.gen.ts`, generated from the OpenAPI spec ([contracts](../contracts.md)).

## 1. The API client (target)

`src/shared/api/client.ts` is the only code that calls `fetch` (**checked**). It sets the base URL `/api/v1`, sends credentials,
parses the error envelope into an `ApiError { status, code, message, fields }`, and exposes typed `GET/POST/PATCH/PUT/DELETE`.
The typed client library is added by a separate issue (needs the owner's yes). Until it lands, features keep using the legacy `src/api` mock layer.

## 2. The five files

```ts
// features/patients/api/keys.ts
export const patientsKeys = {
  all: ["patients"] as const,
  lists: () => [...patientsKeys.all, "list"] as const,
  list: (query: PatientQuery) => [...patientsKeys.lists(), query] as const,
  detail: (id: string) => [...patientsKeys.all, "detail", id] as const,
};

// features/patients/api/service.ts: the ONLY caller of the client
export const patientsService = {
  list: (query: PatientQuery) => client.GET("/departments/{dept}/patients", { params: { path: { dept: query.dept }, query } }),
};

// features/patients/api/queries.ts
export const patientsListOptions = (query: PatientQuery) =>
  queryOptions({ queryKey: patientsKeys.list(query), queryFn: () => patientsService.list(query), select: toPatientPage });
export const usePatients = (query: PatientQuery) => useQuery(patientsListOptions(query));
```

`mappers.ts` holds `toPatientPage` (schema → UI type); `mutations.ts` holds `useVerbNoun` hooks.

## 3. Rules

- **Loaders prefetch, components read.** A route loader calls `queryClient.ensureQueryData(xQueryOptions(…))`; the page calls the matching `useQuery`. No fetching in effects.
- **Keys are hierarchical** and come from `keys.ts`; never inline arrays in components.
- **Invalidate what changed**: a mutation invalidates its feature's `all` key and every other feature key that shows the same data (list a short table in the feature's `mutations.ts` header).
- **Optimistic updates** only for instant controls, with an `onMutate` snapshot and an `onError` rollback.
- **Every query view** renders loading (skeleton), empty and error-with-retry states.
- **Sync state** is shown where data is shown ([ui](ui.md)); offline is a state, not an error.
- **Errors** reach the UI as `ApiError`; show the message with a retry; toast with `sonner` for mutations.

Related: [architecture](architecture.md), [state-management](state-management.md), [feature-modules](feature-modules.md), [testing](testing.md).
Community depth: skill `tanstack-query-best-practices`.
