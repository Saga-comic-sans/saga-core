# React and TypeScript

- React 19; function components; `export function Name({ … }: NameProps)`; no `React.FC`; no component defined inside a component.
- `ref` is a prop; no `forwardRef` in new code. Prefer derived values over effects; effects only for external systems (timers, `matchMedia`, subscriptions) with cleanup, in a named hook.
- Every data view handles four states: pending (skeleton), error (message + retry), empty (plain sentence + next action), success.
- `cond ? <X /> : null`, never `count && <X />`; keys are ids; buttons act, links navigate.
- No speculative `useMemo`/`useCallback`.
- TypeScript strict: no `any`, no non-null `!`, no `@ts-ignore`. Wire types come from `schema.gen.ts` and stop at `mappers.ts`; closed sets are `as const` arrays and unions (not `enum`); every `switch` over a union ends in a `never` check.
- Exported functions declare return types; more than three parameters become one object.
- Parse anything that enters the app untyped (URL search, storage, event payloads) before use.

Related: [architecture](architecture.md), [state-management](state-management.md). Community depth: skills `vercel-react-best-practices`, `vercel-composition-patterns`, `typescript-advanced-types`, `zod`.
