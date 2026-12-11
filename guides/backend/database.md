# Database

PostgreSQL is each hospital's source of truth. Schema: goose migrations in `backend/db/migrations`. Queries: sqlc over pgx/v5
(`backend/sqlc.yaml`: queries in `backend/internal/database/queries`, output in `backend/internal/database/sqlc`, generated).

- **New migration**: `make migrate-new NAME=<name>`. A migration git already tracks is never edited (protected); fix forward with a new one.
- **Generate** after any SQL change: `make gen`. Never edit the generated Go.
- **Queries** are named, parameterised, bounded by a limit or a range, and backed by an index. No string-built SQL.
- **Transactions** are opened by `domain` through an interface that `store` implements, and passed down.
- Ids are UUIDv7. Every mutable row has `version`; every table a hospital shares has `home_hospital_id`.
- `outbox` and `inbox` rows are written and read inside the same transaction as the business change ([nats-outbox skill](../../.claude/skills/nats-outbox/SKILL.md)).
- Local dev database: `postgres://saga:saga@localhost:5441/saga` (hospital a); never copy real patient data.

Related: [architecture](architecture.md), [testing](testing.md). Community depth: skills `golang-database`, `supabase-postgres-best-practices`.
