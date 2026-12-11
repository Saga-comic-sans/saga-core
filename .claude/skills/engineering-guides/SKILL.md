---
name: engineering-guides
description: Which guide, project skill and community skill to load for a saga task, per area. Use at the start of any change.
---

# Engineering guides map

Rules live in `guides/` (index: [guides/README.md](../../../guides/README.md)); the hooks also name the governing guides when you open a file.
Vendored community skills add depth, but **the guides win** where they differ ([ai-workflow](../../../guides/general/ai-workflow.md)).

| Task | Guides | Project skill | Community skills |
| --- | --- | --- | --- |
| any change | [principles](../../../guides/general/principles.md), [domain-rules](../../../guides/general/domain-rules.md), [scope-and-issues](../../../guides/general/scope-and-issues.md) | `saga-domain`, `implement-issue` | none |
| Go service, handler, domain rule | [architecture](../../../guides/backend/architecture.md), [http-api](../../../guides/backend/http-api.md), [errors](../../../guides/backend/errors.md) | `go-service` | `golang-project-layout`, `golang-structs-interfaces`, `golang-error-handling`, `golang-code-style`, `golang-naming` |
| concurrency, context, relay, consumer | [architecture](../../../guides/backend/architecture.md) | `nats-outbox`, `go-service` | `golang-concurrency`, `golang-context` |
| table, migration, query | [database](../../../guides/backend/database.md) | `sqlc-goose` | `golang-database`, `supabase-postgres-best-practices` |
| gRPC, protobuf | [architecture](../../../guides/backend/architecture.md) | `go-service` | `golang-grpc` |
| endpoint or response shape | [contracts](../../../guides/contracts.md), [http-api](../../../guides/backend/http-api.md) | `contracts` | `api-and-interface-design` |
| auth, secrets, PKI | [security](../../../guides/backend/security.md), [config-env](../../../guides/backend/config-env.md) | none | `golang-security`, `security-and-hardening` |
| Go tests | [backend testing](../../../guides/backend/testing.md) | none | `golang-testing`, `golang-stretchr-testify` |
| Go lint, CI | [quality-gates](../../../guides/general/quality-gates.md) | none | `golang-lint`, `golang-continuous-integration` |
| web feature, route | [frontend architecture](../../../guides/frontend/architecture.md), [feature-modules](../../../guides/frontend/feature-modules.md), [routing](../../../guides/frontend/routing.md) | `react-code` | `tanstack-router` |
| web data | [data-layer](../../../guides/frontend/data-layer.md), [state-management](../../../guides/frontend/state-management.md) | `tanstack-query` | `tanstack-query-best-practices`, `zod` |
| web UI | [ui](../../../guides/frontend/ui.md), [i18n](../../../guides/frontend/i18n.md), [accessibility-and-performance](../../../guides/frontend/accessibility-and-performance.md) | `saga-ui` | `web-design-guidelines`, `frontend-design`, `tailwind-design-system`, `accessibility` |
| React, TypeScript | [react-and-typescript](../../../guides/frontend/react-and-typescript.md) | `react-code`, `typescript-code` | `vercel-react-best-practices`, `vercel-composition-patterns`, `typescript-advanced-types` |
| web tests | [frontend testing](../../../guides/frontend/testing.md) | none | `vitest`, `msw`, `playwright-best-practices` |
