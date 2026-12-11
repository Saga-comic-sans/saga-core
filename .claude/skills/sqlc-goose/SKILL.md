---
name: sqlc-goose
description: saga database work: goose migrations that are never edited once committed, sqlc named queries, pgx transactions opened by the domain. Use when changing a table, a migration or a query.
---

# sqlc and goose (short form)

Full rules: [database](../../../guides/backend/database.md).

- New migration: `make migrate-new NAME=<name>`; fix forward with another migration, never edit a committed one (protected).
- Queries live in `backend/internal/database/queries/<module>.sql` as named, parameterised statements, bounded by a limit or range and indexed; then `make gen`. Generated output is protected.
- Ids are UUIDv7; mutable rows carry `version`; rows shared between hospitals carry `home_hospital_id`.
- The domain opens the transaction; `store` methods receive it. Business rows, `audit_events` and `outbox` share it.
- Integration tests run against the compose PostgreSQL, never against real patient data.

Community depth: `golang-database`, `supabase-postgres-best-practices`.
