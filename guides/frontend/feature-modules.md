# Feature modules

A feature is one product capability (patients, resources, workflows, network, analytics, assistant, settings…) with everything it
needs in one folder. Create it with `make new-feature NAME=<kebab-name>`; never by hand (the checker requires the generated files).

## 1. Shape

```
src/features/<feature>/
├── api/
│   ├── keys.ts          query keys (hierarchical)
│   ├── service.ts       the ONLY caller of the API client; returns schema types                  (checked)
│   ├── mappers.ts       schema type → UI type: derived flags, display values
│   ├── queries.ts       queryOptions factories + useX hooks
│   └── mutations.ts     useMutation hooks with invalidation
├── components/          the feature's UI; `index.ts` re-exports what the barrel needs
├── hooks/               optional: use-*.ts used only by this feature                              (checked naming)
├── stores/              optional: *-store.ts, feature-local zustand                                (checked naming)
├── lib/                 optional: pure helpers
├── types/index.ts       UI types
└── index.ts             PUBLIC BARREL: page components, query options, hooks, types
```

## 2. Barrel rules

- Routes and other code import a feature only through `@/features/<feature>` (**checked**).
- The barrel never exports `service` or `mappers` (wire types stay inside the feature).
- Export what a route needs: the page component, the `queryOptions` its loader prefetches, types used in route search params.

## 3. Isolation

- A feature never imports another feature (**checked**). Shared UI moves to `shared/components/common`; shared state to `shared/stores`.
- Copy belongs to the catalogues ([i18n](i18n.md)), under the feature's key prefix (`patients.*`).

Related: [architecture](architecture.md), [data-layer](data-layer.md), [routing](routing.md).
