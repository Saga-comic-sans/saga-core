# Recovery

How a node comes back when it is completely gone: disks, keys and local state
may be lost. Only the offline material (root key, age private keys) and the
copies held by peers are relied on. Backups are in [backups.md](backups.md),
identities in [pki-and-mtls.md](pki-and-mtls.md), membership in
[node-lifecycle.md](node-lifecycle.md).

> **Status.** Implemented (#32): certificate-only revocation and re-admission
> under the same node id, `saga-restore`, `deploy/recovery/recover.sh`, the
> restore, decommission and PD quorum-loss drills, retention alerts and
> expired-send marking. All drills run in the chaos suite
> (`backend/test/chaos/backup_test.go`, `retention_test.go`).

## Offline material and the two-person rule

| Material | Where | Needed for |
|---|---|---|
| Root key (`offline/root.key`) | Offline machine | Signing a re-admitted node's intermediate, admin certificates |
| Age private key per node (`offline/backup-<node>.key`) | Offline machine | Decrypting that node's backups during a restore |
| Admin certificates (`pki.sh new-admin`) | Operators | Revoking, promoting, decommissioning |

Two people take part in every use of offline material: one reads the CSR
fingerprint on the node, the other confirms it on the offline machine before
`sign-node` (as in the admission runbook), and an age key leaves the offline
machine only for the duration of one restore, piped to `saga-restore` on stdin
and never written to the node's disk. Losing the root key itself is an
organisational procedure, not covered here.

## Recovery sequence: rejoin before restore

PD does not depend on the node's Postgres, so a destroyed node first gets its
identity and membership back, and only then restores its database, reading its
backup placement from its own PD.

1. **Revoke the old intermediate.** An admin calls
   `POST /members/<node>/revoke-intermediate` on any PD. Only the old
   certificate's fingerprint goes on the revocation list; the node stays an
   approved member, so peers keep their `to-<node>` consumers and the messages
   waiting in them.
2. **Re-admit with a new identity.** On the new machine `node-csr`, offline
   `sign-node` (same node id; it reuses the node's existing age key, so old
   backups stay readable), `node-install`, `issue`.
3. **Start only PD and the backup agent** (`recover.sh` stops Postgres, the
   node backend, NATS and web first).
4. **PD rejoins** through its seeds. The leader sees an approved member
   presenting a new, unrevoked intermediate: it removes the node from the Raft
   configuration and adds it back as a learner (without marking the member
   removed), so the new, empty PD gets a fresh log. A voter comes back as a
   learner and is promoted again. The node's PD then holds the cluster state,
   including its backup placement (`GET /backups`).
5. **Restore** with `saga-restore`.
6. **Start the rest.** Peers' `to-<node>` consumers deliver what the node
   missed, within stream retention.

`deploy/recovery/recover.sh <node>` (Makefile: `make recover NODE=node-b`) runs
steps 3–6 on the dev stack after steps 1–2.

## saga-restore

Runs on the replacement machine (in the dev stack, inside the node's backup
container) with the node's new `backup` certificate and its age private key on
stdin (`--identity -`) or from a file.

1. **Replicas:** placement computed from the members read from the local PD
   (`--pd`), retried for 90 s; if PD is unreachable, from `--members <file>`
   (the `GET /members` JSON, e.g. from the admission bundle).
2. `ListBackups(<node>)` on each replica (allowed: the caller is the owner's
   `backup` identity, any valid intermediate for that node id).
3. Every listed file is verified (`sigs.Verify`, `wantNode = <node>`, chain at
   signing time); invalid ones are reported and skipped.
4. **Chain selection, no voting:** the newest valid base backup, then the
   longest contiguous valid WAL chain after it, taking each segment from any
   replica that has a valid copy.
5. Fetch, verify checksum and signature again, decrypt.
6. Unpack the base backup into the empty data directory, set
   `restore_command`, `recovery.signal` and optionally `recovery_target_time`
   (`--target-time`), start Postgres, wait for promotion, stop it and remove
   the recovery settings.
7. Report (JSON): base backup and holder, WAL chain and holders, last segment,
   time of the last applied transaction, rejected files and why.

`--dry-run` stops after step 4 and changes nothing.

## What can be lost

- Transactions after the last WAL segment that reached at least one replica
  (at most `archive_timeout`, 60 s, plus the time to push).
- Sends that were in the node's outbox or its local `OUT_` stream but not yet
  consumed by peers.
- Messages addressed to the node that expired (older than the stream's
  `MaxAge`) while it was down.

## Undelivered sends near retention

The relay records the stream sequence of every send (`outbox_sends`). Every
`RETENTION_CHECK_INTERVAL` (1 min) each node compares every `to-<peer>`
consumer's ack floor with its stream's first sequence:

- oldest pending message at 80 % of `STREAM_MAX_AGE` (30 days): warning log
  and `retention.<peer>.alert = true` in `/healthz`;
- messages that left the stream before the peer acked them: their events are
  recorded in `outbox_expired (event_id, peer)` for the sender, so the UI and
  business sagas can retry or compensate; `/healthz` counts them.

## Drills

| Drill | Command | Checks |
|---|---|---|
| Restore | `deploy/recovery/drill-restore.sh node-b` (`make drill-restore`) | Known rows written and safe; Postgres, PD, NATS, backups and certificates destroyed; old intermediate revoked; re-admitted; recovered; row count and checksum equal; node approved and alive in PD; a ping from node-a processed |
| Decommission | `deploy/recovery/drill-decommission.sh <node> <new-owner>` | Member removed on every PD and every node, intermediate revoked, ownership transfer applied once on every node, every owner back to RF copies with no lag |
| PD quorum loss | `deploy/recovery/drill-pd-quorum.sh node-a` | Two voters destroyed; nodes keep messaging from their cache; `pd recover` on the survivor; the others rejoin as learners and are promoted; members and revocations unchanged |

The restore and quorum drills destroy dev state and take a few minutes; they
run in the chaos suite and are a release gate rather than a nightly CI job
(the stack does not fit a CI runner).

## PD quorum-loss runbook

When a majority of voters is lost for good:

1. Stop a surviving PD and run `pd recover` with its normal configuration
   (`docker compose run --rm --no-deps --entrypoint /pd pd-a recover`). It
   applies everything committed in its own log, snapshots, and rewrites the
   snapshot so this PD is the only voter (other members' records become
   non-voters); the old WAL is kept as `wal.before-recover-<time>`.
2. Start it; it elects itself.
3. Wipe the data of every other surviving PD and start them; they rejoin
   through their seeds as learners.
4. Promote back to 3 voters (`POST /members/<a>/promote?with=<b>`).

**Risk:** entries committed by the lost majority but not yet replicated to the
survivor are lost. Members, revocations and transfers are whatever the
survivor had applied.
