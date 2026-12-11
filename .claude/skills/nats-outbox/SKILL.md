---
name: nats-outbox
description: saga event exchange: outbox written with the business change, relay to NATS JetStream, peer consumers into an idempotent inbox, self-describing events. Use when touching events, the outbox or inbox, relays, consumers or JetStream streams.
---

# Events, outbox and inbox (short form)

Source of truth: [nats-architecture](../../../docs/nats-architecture.md) (target design; parts marked Planned are not built) and [architecture](../../../docs/architecture.md).

- An event is self-describing: `event_id`, `origin`, `aggregate`, `aggregate_id`, `version`, `hlc`, `type`, `schema_version`, `data`. Schemas live in `backend/events/v1`.
- The outbox row is written in the same transaction as the business change; the relay publishes committed rows to the hospital's local NATS and marks them sent. A failed publish is retried, never dropped.
- Consumers write to the inbox keyed by `event_id` first, so applying an event twice has no second effect; only the home hospital's events change a replica; stale versions are ignored.
- The node never blocks on NATS, the hub or PD: publishing is asynchronous and local reads keep working.
- Test with an in-process or compose NATS and a restart in the middle; the chaos targets are `make partition H=a` and `make heal H=a`.
- If `docs/nats-architecture.md` and the compose scaffold disagree, ask the owner before building.

Community depth: `golang-concurrency`, `golang-context`.
