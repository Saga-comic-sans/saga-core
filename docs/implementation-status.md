# Implementation status

Audit of `master` at `d9f51b6` (2026-12-11) against the implementation plan.
Read-only inspection; nothing was changed except this file.

## Update: schema and config alignment (issue #23)

Since the audit below, [ADR-005](adr/005-no-replicas-targeted-sends.md)
dropped replicas, and migration `00012_no_replicas_origin_peer.sql` aligned the
schema with it. The audit text below is kept as it was; where it disagrees,
this section wins.

| Item | Status | Evidence |
|---|---|---|
| No replica columns | **Done** | `last_synced_at`, `sync_state`, business-table `hlc`, `home_peer_id`, `peers.is_coordinator`, `node_settings.sync_interval_sec` dropped (`00012`). |
| `origin_peer_id` on business tables | **Done** | `patients`, `record_versions`, `resources`, `workflows`: nullable FK to `peers` (NULL = created here); `staff.home_peer_id` renamed `origin_peer_id`. `mrn`/`code` unique among local rows and per sender. |
| Local `version` (optimistic locking) | **Done** | `bigint` on the four tables; `workflows.version` renamed `published_version`. `UpdatePatient` and `SignRecordVersion` use `WHERE id = $1 AND version = $2` and return a conflict on 0 rows. |
| `NODE_ID` (`node-a`, `node-b`, `node-c`) | **Done** | `internal/platform/config`, compose, `.env.example`, seeder, `peers.node_id`, `node_settings.node_id`. |
| Static `PEERS` | **Replaced** (#30) | Dev and tests only now (`PEERS_STATIC=true`); membership comes from PD. Before #30: Parsed and validated in `config.ParsePeers` (unit-tested); `store.SyncPeers` upserts at startup and marks missing peers removed; set per node in compose. The seeder no longer creates peers. |
| Peer display profiles | **Demo data** | Each node seeds its own profile as its own data; other nodes' profiles are flagged `profile_is_demo`, to be replaced by PD and gRPC. |
| Integration test database | **Done** | `saga_test` on hospital a's Postgres, dropped, recreated and migrated per run (`backend/test/integration/testdb_test.go`); the dev database `saga` is refused. |
| Still open | | JetStream domains `hospital_<h>` in the dev NATS configs; `inbox.origin_peer` keeps its name; `workflow_runs` references a workflow that only exists on the defining node. |

## Update: outbox foundations (issue #24)

Envelope, outbox writes, relay core and inbox helper exist; nothing is sent
over NATS yet. See [events.md](events.md). Where the audit below disagrees,
this section wins.

| Item | Status | Evidence |
|---|---|---|
| HLC | **Done** | `internal/platform/hlc`: 48 bits ms + 16 bits logical, monotonic under a backwards clock, max drift on `Update` (default 1 min). The node seeds it at startup from `max(hlc)` of `outbox` and `inbox` (`outbox.SeedClock`). |
| Event envelope + type registry | **Done** | `outbox.Event`, `Subjects`, `MsgID`, `Registry` (`ping` only); schema `backend/events/v1/envelope.schema.json`, checked by a unit test. `origin` is not stored: every outbox row is this node's. |
| `pg_notify` trigger on outbox insert | **Done** | `00013_outbox_notify.sql`: `pg_notify('outbox', '')` per statement, plus ordering, retention and `hlc` indexes. |
| Outbox write helper | **Done** | `outbox.Emitter.Emit` inside the caller's transaction (validates type and targets); `store.Events` implements `domain.Emitter`. Used only by `POST /api/v1/dev/ping` (`DEV_ENDPOINTS=true`). Earlier product writes (`share.*`, `access.requested`, resources) still insert outbox rows directly and target every peer. |
| Relay core | **Done, not started by the node** | `outbox.Relay`: LISTEN/NOTIFY + 30 s tick, batches of 500 `FOR UPDATE SKIP LOCKED`, ordered publishing, capped backoff, session advisory lock, graceful shutdown. Publishers: in-memory (tests) and a no-op logger. `cmd/node` does not run it until the NATS publisher exists, so rows are not marked published without being sent. |
| Inbox helper | **Done** | `inbox.Process`: inbox row + `apply` in one transaction, duplicates skipped, HLC merged. No consumer calls it yet. |
| Health | **Done** | `/healthz` reports `outbox.unpublished` and `outbox.oldest_age_seconds`. |
| Still open | | NATS publisher, `OUT_<NODE>` streams, peer consumers, retention job (the queries exist). Before the relay runs on a node: move the older outbox writers to `domain.Emitter` (their `hlc` is `UnixMilli()` or `UnixMilli()<<16`, not the node clock, and their types are unregistered); decide whether one target's failing publish may block the others (order is global today); dead-letter `inbox.ErrUnknownOrigin` and `hlc.ErrDrift` in the consumer. |

## 1. Summary

- One node's backend is real for the **identity and platform** areas only:
  - sign-in, sessions, second factor, staff and invites, roles, departments;
  - settings, hospitals list and a hash-chained audit log.
  - 23 of the 74 OpenAPI operations have handlers; the other 51 return
    `501 not_implemented` (`backend/internal/node/api/unimplemented.go`).
- The full schema exists (8 goose migrations: platform, identity, patients,
  records, resources, workflows, notifications, assistant). sqlc queries exist
  only for identity and platform.
- The schema is partly prepared for sync: `outbox`, `inbox`, `home_peer_id`,
  `version`, `hlc` and `last_synced_at` columns. **Nothing writes or reads the
  outbox or inbox**, and there is no HLC implementation.
- Sync, mTLS code, gRPC services, PD (Raft) and discovery are **not started**:
  - `outbox`, `inbox`, `grpc`, `workflow`, all `pd/*`, `platform/mtls` and
    `platform/hlc` contain only `doc.go`;
  - the protos define only `Ping`.
- The dev stack ran 3 hospitals (postgres, NATS leaf, migrate, node, pd, web
  each) plus a shared central NATS server, not the direct mesh. *(Replaced by
  the direct mesh in issue #28.)*
- `web/` is a Vite + React app, not Next.js:
  - auth and settings call the node API (`/api/v1`);
  - patients, records, resources, analytics, network, workflows and assistant
    still run on the in-memory mock (`web/src/api`, `web/src/mocks`).
- The belief "only a single node's backend and frontend exist" is **mostly
  correct**. Three single-node stacks ran side by side, linked through a
  central NATS server, but no data flowed between them.

## 2. Checklist

### Phase 0: single node ready for sync

| Item | Status | Evidence |
|---|---|---|
| UUIDv7 for ids of syncable entities | **Partial** | `backend/pkg/uuid/uuid.go` (`NewV7`), `backend/internal/platform/ids/ids.go`; domain code uses `s.ids.New()` (`domain/identity/*.go`). Ids for patients, records, resources and workflows are not generated anywhere yet, because those endpoints are unimplemented. The DB uses a plain `uuid` type and does not enforce v7. |
| `home_hospital_id` + `version` on syncable tables | **Partial** | Named `home_peer_id` (FK to `peers`), not `home_hospital_id`. `patients`, `resources` and `workflows` have `home_peer_id` and `version` (`00003`, `00005`, `00006`). `record_versions` has `home_peer_id` and `number`, but no `version`. `staff.home_peer_id` is nullable (guests). `shares`, `access_requests`, `loans` and `workflow_runs` were not verified to carry both. |
| `outbox` table, written in the same tx as business changes | **Partial** | The table exists (`00001_platform.sql`) with an envelope-like shape. No sqlc query inserts into it and no domain code writes it. A transaction helper exists (`store.InTx`, `backend/internal/node/store/store.go:34`). |
| `pg_notify` trigger on outbox insert | **Missing** | No `pg_notify`/`LISTEN` in migrations or Go code. |
| `inbox` table (unique `event_id`) | **Done (table only)** | `inbox.event_id uuid PRIMARY KEY` (`00001_platform.sql`); no code uses it. |
| `*_replicas` tables with origin + `last_synced_at` | **Missing (different model)** | No `*_replicas` tables. Replicas share the owner's table, distinguished by `home_peer_id` with a nullable `last_synced_at` ("replicas only"), e.g. `patients`, `record_versions`, `resources`, `workflows`. |
| Event envelope + HLC implementation | **Partial** | The `outbox` columns match the envelope except `origin`, which is implicit. `backend/events/v1/` is empty (`.gitkeep`); there is no Go envelope type. `hlc bigint` columns exist; `backend/internal/platform/hlc/doc.go` is a stub. |

### Phase 1: PKI + mTLS

| Item | Status | Evidence |
|---|---|---|
| Dev cert script: root → per-node intermediate → service certs, SPIFFE SANs, chain files | **Done** (PR #20) | `deploy/pki/pki.sh`: root (`pathlen:1`) → intermediate per node (`pathlen:0`, permitted `DNS:<node>.saga`) → 30-day `grpc`, `nats`, `pd`, `backup` certs with DNS + SPIFFE URI SANs and chain files; `make certs*`. The node-side / offline-side split (`node-csr`, `sign-node`, `node-install`) is on branch `feat/19-dev-pki-mtls`, not merged yet. |
| Admission flow tests | **Pending** | `deploy/pki/pki_test.sh` (`make certs-test`) is on branch `feat/19-dev-pki-mtls`, not merged yet. |
| `internal/platform/mtls` (TLS 1.3, client cert verify, peer ID, revocation hook) | **Done** (PR #20) | `ServerConfig`, `ClientConfig`, `RevocationChecker`, `RequireService`, `PeerNodeID` (SPIFFE + DNS cross-check), hot reload. Not wired into any service yet. |
| Handshake tests | **Done** (PR #20) | `backend/internal/platform/mtls/mtls_test.go` (valid, wrong root, missing intermediate, wrong name, name-constraint violation, revoked, service check, TLS 1.2); `backend/cmd/mtlssim` simulation. |

### Phase 2: multi-node sync

| Item | Status | Evidence |
|---|---|---|
| Compose with ≥2 nodes, per-node NATS, pair networks, cert aliases | **Done** (#28) | `deploy/compose/docker-compose.yml`: 3 nodes, standalone NATS each, `saga-wan-ab/ac/bc`, aliases `nats.<node>.saga`, `grpc.<node>.saga`, `pd.<node>.saga`. |
| NATS configs: JetStream, mTLS, `verify_and_map` | **Done** (#28) | `deploy/nats/entrypoint.sh` generates the config from `NODE_ID` and `PEERS`: TLS 1.3, `verify_and_map`, the local backend with full permissions, each peer limited to its own consumer. |
| `OUT_<NODE>` stream creation | **Done** (#28) | `natsio.Setup` at startup: stream and `to-<peer>` consumers, idempotent. |
| Relay | **Done** (#24, #28) | `outbox.Relay` started by `cmd/node` with `natsio.Publisher`. |
| Peer consumers | **Done** (#28) | `natsio.PeerConsumer`: `inbox.Process`, ack after commit, poison messages to `dead_letters` after 5 deliveries. Only `ping` has a handler. |
| gRPC `GetPatient` + fallback | **Missing** | `backend/proto/node/v1/health.proto` has `Ping` only. |
| Partition/heal and restart tests | **Done** (#28) | `backend/test/chaos` (tests 1–11 of #28), Makefile `partition`, `heal`, `cut`, `link`. |

### Phase 3: PD

| Item | Status | Evidence |
|---|---|---|
| Raft Ready loop, WAL + snapshots, FSM | **Done** (#33) | `internal/pd/raftnode` (Ready loop, etcd WAL and snapshots, ReadIndex, compaction), `internal/pd/fsm` (versioned commands, members, config), `internal/pd/transport` (mTLS gRPC stream), `internal/pd/api`; static 3 voters. In-process tests (`raftnode/cluster_test.go`) and `backend/test/chaos/pd_test.go`. |
| Bootstrap, join as learner, auto-approval, promotion | **Done** (#29) | `internal/pd/server` (startup decision, join through seeds with forwarding and chain re-verification, admin promote/demote with the 3-or-5 voter rule); `pki.sh sign-node --seeds/--seeds-from`, `node-install` installs `seeds.json`. In-process tests `internal/pd/server/server_test.go` with a Go test PKI. |
| Leases, revocation list, admin API | **Done** (#29) | `renew_lease`, `revoke`, `decommission`, `update_profile` commands in `internal/pd/fsm`; revocation checked in every PD handshake; HTTPS admin endpoints behind `pki.sh new-admin` certificates. Compose: pd-a bootstraps, pd-b/pd-c join; the chaos suite promotes them through the admin endpoint. |

### Phase 4: discovery

| Item | Status | Evidence |
|---|---|---|
| PD `Watch` API | **Done** (#30) | `PDService.Watch` in `internal/pd/server/watch.go`: snapshots on change, own backend only, `has_leader`. |
| Watcher, member cache | **Done** (#30) | `internal/node/cluster`: on-disk cache, `cluster.source`/`age_seconds` in `/healthz`, cache kept when PD is down or without quorum. |
| `peers` from PD, reconciler | **Done** (#30) | `cluster.Reconciler`: `peers` rows, `to-<peer>` consumers, peer connections, NATS users; idempotent (unit tests). Static `PEERS` only behind `PEERS_STATIC=true`. |
| NATS permissions follow membership | **Done** (#30) | Users file + reload ([ADR-006](adr/006-nats-permissions-follow-pd.md)). |
| Revocation in node mTLS, ownership transfers | **Done** (#30) | `mtls.WithRevocation` backed by the snapshot; `ownership_transfers` (migration 00017), applied once and audited. Chaos tests `backend/test/chaos/membership_test.go`. |

### Phase 5+: ownership, operations, recovery

| Item | Status | Evidence |
|---|---|---|
| Recovery: certificate-only revoke, re-admission, saga-restore, recover script | **Done** (#32) | PD `revoke-intermediate` and same-id re-admission; `cmd/saga-restore` (verified chain selection across replicas, PD placement with a member-file fallback, PITR, dry-run); `deploy/recovery/recover.sh`. See [recovery.md](recovery.md). |
| Restore, decommission and PD quorum-loss drills | **Done** (#32) | `deploy/recovery/drill-*.sh`, run by `backend/test/chaos/backup_test.go`; `pd recover`. |
| Retention alerts, expired sends | **Done** (#32) | `natsio.Retention`, `outbox_sends`/`outbox_expired` (migration 00021), `/healthz` `retention`. |
| Ownership enforcement + transfer, decommission, sagas | **Missing** | `home_peer_id` columns exist; no enforcement code. `internal/node/workflow/doc.go` only. `workflows`/`workflow_runs` tables are for clinical workflows (UI feature), not sagas. |
| Backups | **Done** (#31) | `cmd/backup` (`saga-backup push` as `archive_command`, agent), `internal/backup` (queue, age encryption, `sigs` signatures, rendezvous placement, `backup/v1` with receiver checks, W safety, re-replication, retention, quotas), PD `ReportBackup` and `backup.*` settings. Unit and in-process tests in `internal/backup`, chaos tests `backend/test/chaos/backup_test.go`. Restore: recovery issue. See [backups.md](backups.md). |
| Anti-entropy, PD quorum-loss runbook | **Missing** | Not found. |

## 3. Build and test results

| Command | Result |
|---|---|
| `go build ./...` (backend) | OK |
| `go vet ./...` | OK |
| `go test ./...` | OK. Tests in `internal/node/api`, `domain/identity`, `domain/platform`, `seed`; `store` has a test file but runs no tests. Everything else has no tests. |
| `go test -tags integration ./test/integration` | **Not run.** It defaults to the dev stack's `hospital_a` database (`localhost:5441`) and reseeds it, so it is not read-only. |
| `sqlc compile` (sqlc 1.31.1, Docker) | OK |
| `buf lint` (buf 1.76.0, Docker) | OK |
| `pnpm typecheck` (web) | OK after `pnpm install --frozen-lockfile`. It failed before that because local `node_modules` lacked `openapi-fetch`, which is in the lockfile. |

## 4. Gaps and risks

1. **Outbox not wired.** The one transaction helper (`store.InTx`) is used by
   identity and platform, which are local-only data. The first syncable writes
   (patients, records, resources) do not exist yet. Adding the outbox write
   now, before those endpoints are built, avoids retrofitting.
2. **Replica model decided implicitly.** Owner rows and replica rows share one
   table, told apart by `home_peer_id` and `last_synced_at`.
   - Unique keys like `UNIQUE (home_peer_id, mrn)` work for that.
   - Local indexes, the FK to `departments`/`staff` and `attending_id` will
     reference rows that may not exist on the replica node, e.g. a remote
     staff member or a remote department id.
3. **Foreign keys across ownership.** `patients.department_id REFERENCES
   departments(id)`, `attending_id REFERENCES staff(id)` and
   `record_versions.author_id REFERENCES staff(id)` will fail when applying a
   replica whose referenced rows are not local.
4. **Two identities for a node.**
   - The env uses `HOSPITAL_ID=hospital_a` (`internal/platform/config`).
   - `peers.node_id` and `node_settings.node_id` use `node-03`-style ids.
   - Certificates use `node-a`.
   - Nothing maps these to each other.
5. **Membership in Postgres.** The `peers` table stores status, latency,
   `last_seen_at` and sync progress. This overlaps with PD's member records and
   leases and could diverge from them.
6. **`hlc` defaults to 0** on all synced tables and the HLC is not
   implemented, so ordering cannot yet be compared.
7. **`version` semantics differ.** `workflows.version` defaults to 0 ("published
   version"), `patients`/`resources` default to 1, and `record_versions` uses
   `number`. A consumer's version check needs one rule.
8. **Integration tests target the dev stack database.** They default to the
   dev stack's own database and reseed it.
9. **A central NATS server was baked into the stack** (service, Makefile
   targets, leaf config and certificate). Removed in issue #28.
10. **Web still mostly mocked.** 7 of 9 app screens use `web/src/api` mocks.
    The backend endpoints they need are among the 51 unimplemented ones.

## 5. Conflicts with the design

1. **Frontend is Vite + React** (`web/package.json`), not Next.js.
2. **Compose used a central NATS server with leaf nodes**, not direct
   node-to-node sync (resolved in issue #28).
3. **`home_peer_id`** is used instead of `home_hospital_id`.
4. **Replicas live in the owner tables**, not in `*_replicas` tables.
5. **`outbox.to_peer_ids`** allows per-peer targeting. The design publishes
   every event to the node's single `OUT_<NODE>` stream for all peers.
6. **`peers.is_coordinator`** implies a coordinating node. The design has no
   permanent coordinator; the PD leader can move.
7. **`node_settings.sync_interval_sec`** implies periodic sync. The design uses
   LISTEN/NOTIFY with a safety tick in the relay.
8. **`inbox` keeps `origin_peer`, `type` and `hlc`** but not `aggregate`,
   `aggregate_id` or `version`. The version check would have to read the target
   row instead.
9. **PKI:** one flat dev CA versus root → per-node intermediate
   (`docs/pki-and-mtls.md` open questions).
10. **Peer discovery:** `peers` rows come from the seeder; the design takes
    them from PD (static `PEERS` before PD), which is not present.

## 6. Recommended next step

**Finish Phase 0.** Phases 1–2 build on the outbox, inbox, envelope and HLC,
and the first syncable endpoints are about to be written. Tasks, in order:

1. **Decide the open schema questions** and record them in an ADR:
   - `home_peer_id` vs `home_hospital_id`;
   - replicas in owner tables vs `*_replicas`;
   - the single `version` rule;
   - how replica rows handle FKs to non-local staff and departments;
   - one node id format.
2. **Implement `internal/platform/hlc`** (physical + logical counter packed in
   `bigint`, `Now`, `Update(remote)`) with unit tests.
3. **Define the event envelope:** a Go type in `internal/node/outbox` and a JSON
   schema in `backend/events/v1/`, including `origin`.
4. **Add a migration with a `pg_notify` trigger** on `outbox` insert. Add
   `inbox` columns too, if task 1 requires them.
5. **Add sqlc queries:** `InsertOutboxEvent`, `ListUnpublishedOutbox`,
   `MarkOutboxPublished`, `InsertInboxIfAbsent`.
6. **Add a domain helper** that writes the business change and its outbox event
   in one `InTx`. Use it in the first syncable write (`CreatePatient` /
   `UpdatePatient`), with UUIDv7 ids and a `version` bump.
7. **Add tests:**
   - a rolled-back transaction leaves no outbox row;
   - a duplicate `event_id` in the inbox is a no-op;
   - HLC monotonicity.

   Point integration tests at a dedicated test database, not the dev stack.
