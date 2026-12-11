---
name: typescript-code
description: How TypeScript is written in saga web: schema types stop at mappers, no escape hatches, unions over flags, exhaustive switches. Use when writing or reviewing any TypeScript.
---

# TypeScript in saga

Full rules: [react-and-typescript](../../../guides/frontend/react-and-typescript.md).

- Wire types come from `@/shared/api/schema.gen.ts` and stop at `api/mappers.ts`; UI types live in the feature's `types/`. Anything untyped entering the app is `unknown` until parsed.
- No `any`, no `!`, no `@ts-ignore`; `as const` and `satisfies` are the routine assertions.
- Closed sets are `as const` arrays plus unions (never `enum`); states are discriminated unions; every `switch` ends in a `never` check.
- Exported functions declare return types; more than three parameters become one object; `import type` for types.

Community depth: `typescript-advanced-types`, `zod`.
