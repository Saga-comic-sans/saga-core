# Backups

Each node's Postgres WAL and base backups are encrypted, signed and stored on
`RF` other nodes chosen by deterministic placement. The nodes holding them
cannot read them. PD stores placement metadata only, never backup data.
Identities are in [pki-and-mtls.md](pki-and-mtls.md), membership in
[service-discovery.md](service-discovery.md).

> **Status.** Implemented (#31): archiving, base backups, encryption and
> signatures, rendezvous placement, the `backup/v1` service with its receiver
> checks, W-based safety, re-replication, retention, quotas and PD metadata.
> **Planned:** restore and point-in-time recovery (recovery issue), S3/RustFS
> storage.

## Base backups and WAL

A node's backups are two kinds of files, and a restore needs both:

| | Base backup | WAL segment |
|---|---|---|
| What | A full copy of the database at one moment | Every change since, in 16 MB files |
| Made by | `pg_basebackup`, daily or on demand | Postgres's `archive_command`, about every minute (`archive_timeout = 60`) or when a segment fills |
| Example | `base-20261211T020000Z-000000010000000000000040` | `000000010000000000000040` … `00000001000000000000007B` |
| Alone | The database as of 02:00 | Nothing: WAL replays only on top of a base |

`base (02:00) + WAL 040 → 07B = the database as of 13:59`. Base backups only
would lose up to a day; WAL keeps the loss to about a minute. Retention keeps
the last `keep_base` bases and the WAL after the oldest of them.

## The backup agent

One process per hospital, `saga-backup run`, in its own container
(`backup-<h>`).

- **For its own node:** picks up the WAL segments Postgres hands it
  (`saga-backup push` only copies to local disk, never the network), takes the
  base backups, encrypts and signs every file, pushes it to the node's
  replicas with one queue per replica, applies retention and reports to PD.
- **For other nodes:** accepts files only from the owner's `backup` identity
  when it is a current replica, checks them, fsyncs before acking, takes over
  or releases copies when placement changes, and serves `ListBackups`/`Fetch`
  to the owner during a restore.
- **Holds:** the node's `backup` certificate and key, `root.crt`, the age
  **public** key. **Never** the age private key; only `saga-restore` uses it,
  for one restore.
- **Health:** `GET :9080/healthz` (queue, oldest unsafe file, last base backup,
  lag per replica, rejections).

## Pieces

```mermaid
flowchart LR
    PG["postgres<br/>archive_command =<br/>saga-backup push %p %f"] -->|"copy + fsync<br/>(no network)"| Q[("outgoing/incoming")]
    BB["pg_basebackup<br/>(daily, on demand)"] --> Q
    Q --> P["encrypt (age) + sign (sigs)"]
    P --> R[("outgoing/ready<br/>.age + .sig.json")]
    R -->|"backup/v1 over mTLS<br/>one queue per replica"| R1["replica 1<br/>peers/&lt;owner&gt;/"]
    R -->|""| R2["replica 2<br/>peers/&lt;owner&gt;/"]
    A["agent"] -.->|"batched report"| PD["local PD"]
```

| Piece | Where |
|---|---|
| `saga-backup push <path> <name>` | Runs inside the Postgres container as `archive_command`. Copies the file into `BACKUP_DIR/outgoing/incoming`, fsyncs it and its directory, and exits 0. It never touches the network, so archiving keeps working with every replica unreachable |
| `saga-backup run` | The backup agent, one container per node (`backup-<h>`), with the node's `backup` certificate, `root.crt` and `backup.pub`. It never has the age private key |
| Image | `backend/docker/backup.Dockerfile`: `postgres:16-alpine` plus `saga-backup`, used by both the Postgres and the agent container (it needs `pg_basebackup`) |
| Postgres settings | `wal_level=replica`, `archive_mode=on`, `archive_command='saga-backup push %p %f'`, `archive_timeout=60`, `hba_file=deploy/postgres/pg_hba.conf` (allows replication connections for `pg_basebackup`) |

Postgres archives WAL segments, `.backup` labels, `.history` timeline files
and `.partial` segments; all are protected and replicated like segments.

## Protection layers

For every file, before it leaves the node:

1. SHA-256 of the plaintext;
2. encryption with the node's age public key (`backup.pub`, X25519 or the
   post-quantum hybrid type that `age-keygen` 1.4 generates); only the offline
   key `backup-<node>.key` decrypts;
3. a sidecar `<file>.sig.json` signed with the `backup` service key
   (`internal/platform/sigs`, ECDSA P-256): owner, file name, plaintext and
   ciphertext SHA-256, size, signing time and the signing chain.

`sigs.Verify(sidecar, cipherSHA256, roots, wantNode=owner, revoked)` checks the
chain to the root at signing time, the leaf `spiffe://saga/<owner>/backup`, the
revocation list and the signature. Replicas verify on receipt and on every
`ListBackups` (a tampered file is listed with `valid: false`).

## Placement

```
replicas(owner) = top rf(owner) members by sha256(owner, member), owner excluded
```

- Candidates: approved PD members that are up, or down for less than
  `backup.down_grace`.
- Rendezvous hashing, so every node computes the same replicas from the same
  member list, and adding or removing one member moves few placements.
- Diversity (`backup.diverse`, default on): avoid two replicas in the same
  `city` of the PD profile while enough other members exist.
- `rf` above the candidates − 1: all candidates are used and the health
  reports `under_replicated`.

| Setting (PD config, admin `PUT /config/{key}`) | Default | Env fallback before PD config exists |
|---|---|---|
| `backup.default_rf` | 2 | `BACKUP_RF` (must be equal on all nodes) |
| `backup.rf.<node>` | | |
| `backup.write_quorum` (W ≤ rf) | 1 | `BACKUP_WRITE_QUORUM` |
| `backup.keep_base` | 3 | `BACKUP_KEEP_BASE` |
| `backup.down_grace` | 24h | `BACKUP_DOWN_GRACE` |
| `backup.diverse` | true | `BACKUP_DIVERSE` |

The agent reads these from its local PD every 30 s (local reads) and keeps the
last values while PD is unreachable.

## Transfer: `backup/v1`

`PushWAL`, `PushBaseBackup` (client streams of 256 KiB chunks, sidecar in the
first), `ListBackups(owner)`, `Fetch(owner, file)`, `Delete(owner, files)`.
Only `backup` identities connect (`RequireService("backup")`, revocation
checked). A push is accepted only if every check passes:

| Check | Refusal |
|---|---|
| Caller is the owner's `backup` identity (any valid intermediate for that node ID) | `PermissionDenied` |
| This node is a current replica of the owner | `PermissionDenied` |
| Received bytes match the sidecar's size and ciphertext SHA-256 | `DataLoss` |
| `sigs.Verify` with `wantNode = owner` | `PermissionDenied` |
| WAL contiguity per timeline: the previous segment is present (unless this replica has no earlier segment) | `FailedPrecondition "wal gap: missing <seg>"`; the sender re-pushes from the gap |
| Owner quota (`BACKUP_QUOTA_BYTES`) | `ResourceExhausted`, reported in health |

The file and sidecar are fsynced before the ack. `Delete` is accepted from the
owner only. `ListBackups` and `Fetch` are accepted from the owner's `backup`
identity (so a re-admitted owner with a new intermediate can read its backups)
and from current replicas of that owner (re-replication); everyone else is
refused. Stored files are re-verified on listing against the chain at signing
time, without the revocation list, so revoking a destroyed node's old
intermediate does not invalidate the backups it signed before.

The sender keeps one worker per replica with its own capped backoff (1 s to
30 s), so a slow or absent replica never blocks the others. Acks are persisted
(`state/acks.json`); on (re)connect a worker lists what the replica already
holds and resumes in order. A new replica receives every retained file.

## Durability

A file is **safe** once `W` replicas have acked it.

`GET :9080/healthz` (agent):

| Field | Meaning |
|---|---|
| `backup.queue_size` | Files not yet safe (plus files still being encrypted) |
| `backup.oldest_unsafe_age_seconds` | Age of the oldest unsafe file |
| `backup.last_base_backup_at` | Newest base backup in the queue |
| `backup.replicas.<node>.lag`, `.last_error` | Files that replica still lacks, and why |
| `backup.under_replicated`, `rf`, `write_quorum` | Placement health |
| `backup.rejections.<owner>` | Pushes this node refused (e.g. quota) |
| `placement`, `cluster` | Current replicas, membership source |

## Re-replication

On every PD snapshot and every 2 s tick:

- **Owner online:** the owner pushes to its current replicas. A replica that
  left the placement keeps each file until the current replicas hold at least
  `min(rf, replicas)` valid copies of it; the owner then deletes those files on
  the old replica, so no file ever drops below RF valid copies.
- **Owner offline** (removed, revoked, or down longer than `down_grace`): each
  current replica pulls the latest base and later files it lacks from the
  other holders (`ListBackups` + `Fetch`, verified). Holders that are no longer
  replicas keep their copies until the owner is back and releases them.

## Retention

The owner keeps the last `backup.keep_base` base backups and all WAL from the
start segment of the oldest kept one. Older files that are safe are deleted on
every replica that holds them, then from the owner's queue.

## Storage layout

```
/var/lib/saga/backups/
  outgoing/incoming/<file>                 plaintext, from push / pg_basebackup
  outgoing/ready/<file>.age, .sig.json     protected, waiting for or past W acks
  peers/<owner>/wal/<file>.age, .sig.json  other nodes' backups held here
  peers/<owner>/base/<file>.age, .sig.json
  state/acks.json, members.json
```

`backup.Storage` (`Put`, `Get`, `List`, `Delete`, `Stat`) has one filesystem
implementation (`backup.FS`); an S3 or RustFS implementation with object lock
can be added behind the same interface.

## PD metadata

The agent reports to its local PD (`PDService.ReportBackup`, only its own
node's `backup` identity), at most every 30 s and only when something changed:
replicas, latest base backup and time, latest safe WAL segment per replica.
PD stores it in the FSM (`backup_report`) and serves it at `GET /backups`.

## Admin

- `POST https://<backup>:9444/base-backup` (admin certificate,
  `pki.sh new-admin`): take a base backup now.
- `pki.sh backup-key <node>`: create the age key pair of a node admitted
  before backups existed; the public key goes to the node, the private key
  stays offline. Without the `age-keygen` CLI, `pki.sh` runs the pinned
  `filippo.io/age/cmd/age-keygen` with `go run`.
