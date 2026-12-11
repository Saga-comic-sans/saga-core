# Events between nodes

How a node hands data to another node: an event written to the `outbox` in
the business transaction, relayed to NATS, applied once through the `inbox`.
Topology and failure handling: [nats-architecture.md](nats-architecture.md).
Code: `backend/internal/node/outbox`, `backend/internal/node/inbox`,
`backend/internal/platform/hlc`.

## Envelope

Schema: [`backend/events/v1/envelope.schema.json`](../backend/events/v1/envelope.schema.json).
Go type: `outbox.Event`. JSON is snake_case.

| Field | Meaning |
|---|---|
| `event_id` | UUIDv7 made by the origin; the deduplication key. |
| `origin` | Sender's node id (`node-a`). Not stored in `outbox`: every row there is this node's. |
| `to` | Receiving node ids (`["node-b"]`), or the string `"all"` for every peer (`outbox.to_peer_ids` NULL). |
| `type` | Registered type, e.g. `ping`. |
| `aggregate`, `aggregate_id` | What the event is about. `aggregate_id` defaults to `event_id`. |
| `hlc` | Hybrid logical clock: 48 bits Unix ms, 16 bits logical counter. Above 2^53, so not exact as a JavaScript number. |
| `schema_version` | Version of `data` for this type, from the registry. |
| `occurred_at` | When the event was written (UTC). |
| `data` | Type-specific JSON object. |

## Subjects and message ids

One message per target: `saga.<origin>.to.<target>.<type>`, e.g.
`saga.node-a.to.node-b.ping`. A broadcast is one message on
`saga.<origin>.to.all.<type>`. The message id is the `event_id`; for an event
with several targets it is `<event_id>:<target>`, so each copy is
deduplicated on its own.

## Type registry

`outbox.DefaultRegistry` maps each type the node may emit to its schema
version. `Emit` refuses an unregistered type. Every type but `ping` has a data
schema under `backend/events/v1/<type>.schema.json`; `TestDataSchemas` checks
that each registered type has one and that the sender's Go type matches it.

| Type | Sent when | Receiver | Schema |
|---|---|---|---|
| `ping` | `POST /dev/ping` | logs it | — |
| `workflow.published` | a definition is published or restored (to its targets or `all`); after a demo reset | stores a read-only copy keyed by (origin, code), newest `published_version` wins ([ADR-007](adr/007-workflow-definitions-published-to-peers.md)) | `workflow.published.schema.json` |
| `workflow.archived` | an active definition is archived | archives its copy | `workflow.archived.schema.json` |
| `run.created` | a workflow is launched (`POST /workflows/{id}/runs`), to the chosen targets | stores the definition it carries, then the run with the same id (incoming, pending) and a node-wide notification | `run.created.schema.json` |
| `run.answered` | a target accepts or declines (`POST /requests/{id}/respond`), to the launching node | records the answer once per hospital; the run is accepted on the first counted accept, declined once every target declined; notifies the launcher | `run.answered.schema.json` |
| `run.fulfilled` | the launching node marks an accepted run fulfilled (`POST /requests/{id}/fulfil`), to the hospitals whose accept counted (first `max_responders`) | marks its accepted copy fulfilled | `run.fulfilled.schema.json` |

A handler that gets invalid data returns a validation error; the node logs and
drops the message, since redelivery cannot fix it. Any other error is retried.

To add a type:

1. Add it to `DefaultRegistry` with schema version 1 (bump the version when
   `data` changes incompatibly, and keep reading the old one).
2. Add a schema for its `data` under `backend/events/v1/`.
3. Emit it from the domain service, inside the business transaction (below).
4. On the receiving side, apply it through `inbox.Process`.

## Emitting

Domain code depends on `domain.Emitter` (implemented by `store.Events`) and
emits in the same transaction as the business write, so a rolled-back write
sends nothing:

```go
err := s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
    // business write and audit row, using tx...
    _, err := s.events.Emit(ctx, tx, domain.PeerEvent{
        Type: "ping", Aggregate: "node", To: []string{"node-b"}, Data: map[string]string{"message": "ping"},
    })
    return err
})
```

`Emit` checks that the type is registered and that every target is a known,
active peer other than this node (or `all` alone); it fills `event_id`,
`origin`, `hlc`, `schema_version` and `occurred_at`. A refused event is a 422
`validation` error through the API.

`POST /api/v1/dev/ping` (admins, only with `DEV_ENDPOINTS=true`) emits a `ping`
to one peer, to exercise the flow end to end.

## Relay

`outbox.Relay` publishes committed rows through an `outbox.Publisher`:

- a dedicated connection holds a session advisory lock (one active relay per
  database; the others wait) and `LISTEN outbox`; the trigger from
  `00013_outbox_notify.sql` notifies on every insert, plus a 30 s safety tick
  and a drain on startup;
- up to 500 rows per transaction, `FOR UPDATE SKIP LOCKED`, ordered by
  `(created_at, event_id)`;
- each target is published in order; the first failure stops the batch, only
  rows fully published are marked, and the retry waits with capped
  exponential backoff (max 30 s);
- a crash between publish and mark re-publishes with the same message id,
  which the stream deduplicates.

Publishers today: `MemoryPublisher` (tests) and `LogPublisher` (no-op). The
NATS publisher is Planned, and `cmd/node` does not start the relay until it
exists.

## Receiving

`inbox.Process(ctx, db, clock, event, apply)` merges the event's HLC into the
node clock (refusing one more than a minute ahead), then in one transaction
inserts the `inbox` row and runs `apply`. A duplicate returns `false` without
calling `apply`; an `apply` error rolls both back. Ack the message only after
`Process` returns no error. `inbox.ErrUnknownOrigin` and `hlc.ErrDrift` are
not fixed by redelivery: the consumer (Planned) must dead-letter them.

Aggregate versions are local (ADR-005) and are not part of the envelope; the
`outbox.version` column is written as 1.

Order is `created_at` at emit time, not commit time: of two concurrent
transactions, the one stamped earlier may commit after the relay has published
the later one. Receivers must not rely on a strict order across aggregates.

## Health and retention

`/healthz` reports `outbox.unpublished` and `outbox.oldest_age_seconds`.
`DeletePublishedOutboxOlderThan` and `DeleteInboxOlderThan` prune in bounded
batches; no job runs them yet.
