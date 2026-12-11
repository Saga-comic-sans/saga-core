---
name: saga-domain
description: The saga system rules in short form: local-first hospitals, single-writer ownership, events with outbox and inbox, never blocking on the hub or PD, audit. Use when code touches any rule about data ownership, sync or inter-hospital exchange.
---

# saga rules (short form)

Full rules: [domain-rules](../../../guides/general/domain-rules.md), [architecture](../../../docs/architecture.md), [nats-architecture](../../../docs/nats-architecture.md).

- **Local first**: a hospital keeps working with no WAN, hub or PD. Offline is a state, not an error.
- **Single writer**: each record has a `home_hospital_id`; only the home hospital writes it; others hold read-only replicas with a last-synced time. No cross-hospital consensus for patient data; Raft only for network metadata (PD).
- **Ids and events**: UUIDv7 ids; every event carries `event_id`, `origin`, `aggregate`, `aggregate_id`, `version`, `hlc`, `type`, `schema_version`, `data`.
- **Exchange**: outbox row in the business transaction, relay publishes, peers consume into an inbox that makes effects idempotent.
- **Sharing**: a share carries a purpose and an expiry and is read-only; refusals carry a reason.
- **Audit**: every record read and write is audited.
- **Parts marked Planned** in the docs are not built; do not code against them as if they were.
- Product requirements and decisions: the PRD in the parent `Devfest26` repo and its decision log.
