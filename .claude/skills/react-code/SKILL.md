---
name: react-code
description: How React components, routes and hooks are written in saga web: thin routes, feature barrels, four data states, effects only for external systems. Use when writing or reviewing any component, route or hook.
---

# React in saga

Full rules: [react-and-typescript](../../../guides/frontend/react-and-typescript.md), [architecture](../../../guides/frontend/architecture.md), [routing](../../../guides/frontend/routing.md).

- New code lives in `src/features/<feature>` (generator: `make new-feature NAME=<name>`); routes import the feature barrel only and stay thin.
- `export function Name({ … }: NameProps)`; no `React.FC`, no default export outside routes, no component defined inside a component; `ref` is a prop.
- Before `useEffect`: derive in render, act in the handler, fetch with `useQuery`, reset with `key`, write the URL with `navigate`. Effects only for external systems, with cleanup.
- Every data view: pending (skeleton), error (message + retry), empty (plain sentence + next action), success.
- `cond ? <X /> : null` (never `count && <X />`); keys are ids; buttons act, links navigate.
- No speculative `useMemo` or `useCallback`.

Community depth: `vercel-react-best-practices`, `vercel-composition-patterns`.
