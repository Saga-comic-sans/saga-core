# ADR-007: Workflow definitions are published to peers

- **Status:** accepted
- **Date:** 2026-12-11
- **Deciders:** saga maintainers

## Context

A workflow run (a network request) is launched on one node and answered on
others. `workflow_runs.workflow_id` references `workflows(id)`, a row that only
existed on the defining node, so a target could not store a received run
([nats-architecture](../nats-architecture.md), open question 3). The product
also asks to "publish a definition to the network" (FR-WFL-011) and to list
"own and peer-published workflows" (`GET /workflows`).

## Decision

- **Publishing sends the definition** (`workflow.published`) to its targets,
  or to `all` when it targets every hospital. Archiving an active definition
  sends `workflow.archived`; restoring it sends `workflow.published` again.
- **The receiver stores the copy as its own row** (ADR-005): a local id,
  `origin_peer_id` = the sender, keyed by `(origin_peer_id, code)`. It is
  read-only (403 on save, publish, archive). An older `published_version` never
  replaces a newer one; the same version may (re-publish after a reset,
  restore).
- **Peer and staff references travel as node ids and text.** Targets are sent
  as node ids and mapped to the receiver's own peer ids; `defined_by` is a name.
- **Late joiners and resets.** Broadcasts stay in the sender's stream for 30
  days and a new peer's consumer reads the stream from the start, so a node
  that joins later receives the broadcast definitions. After a demo reset the
  node republishes its active definitions.
- **A run is applied against the received copy.** `run.created` also carries
  the definition it was launched from, so a target that lost its copy (older
  than the stream, reset) stores it again before storing the run.

## Alternatives considered

- **Snapshot on the run only** (nullable `workflow_id`, title and fields as
  text on the run): simpler, but targets would not list peer definitions, and
  the run would carry the whole definition anyway.
- **Live gRPC read of the definition when a run arrives:** needs the sender
  online when the target applies the run, which breaks the queued-send model.
- **Re-send every definition when the reconciler adds a peer:** not needed
  while the stream replays broadcasts to new consumers; `run.created` covers
  what the stream no longer holds.

## Consequences

- `workflow_runs.workflow_id` keeps its foreign key on every node.
- Each node lists its own definitions and those of its peers; codes can repeat
  across hospitals (`WF-014` of each node), told apart by `definedBy`.
- A definition targeted at some hospitals is not sent to a node added later;
  the defining hospital re-publishes it with that node in its targets.
- Changes to a published definition reach peers only when it is published
  again (new `published_version`).
