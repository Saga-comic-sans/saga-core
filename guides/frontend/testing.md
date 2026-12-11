# Frontend testing

Target stack: Vitest + React Testing Library + MSW (a separate issue adds them; none is installed yet). Until then the gate is `tsc --noEmit`, `vite build` and the architecture checker.

- Tests mirror `src`: `src/features/patients/api/mappers.ts` → `tests/features/patients/api/mappers.test.ts`.
- Test every `mappers.ts` and the API client; every pure helper in `lib/`; each page's four states and its main interactions.
- Query by role and accessible name; test ids only when nothing accessible exists.
- MSW handlers return shapes typed from `schema.gen.ts`; unhandled requests fail the test.
- One behaviour per test, named as the behaviour. No sleeps; use auto-waiting queries.
- Use a fixed clock for time-dependent UI.

Related: [data-layer](data-layer.md). Community depth: skills `vitest`, `msw`, `playwright-best-practices`.
