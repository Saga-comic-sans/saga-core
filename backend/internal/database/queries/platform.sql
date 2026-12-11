-- Platform module: peers (hospitals), node settings, audit log.
-- peers is a local projection of membership: this node (is_self, from NODE_ID)
-- and the other nodes from the static PEERS config (PD later). Rows are never
-- deleted; a node that leaves PEERS gets removed_at.

-- name: ListPeers :many
SELECT * FROM peers WHERE removed_at IS NULL ORDER BY is_self DESC, name LIMIT 500;

-- name: GetPeer :one
SELECT * FROM peers WHERE id = $1;

-- name: RenameSelfPeer :execrows
-- The self row is found by is_self, so a NODE_ID change renames it.
UPDATE peers SET node_id = $1, status = 'local', removed_at = NULL, updated_at = $2 WHERE is_self;

-- name: InsertSelfPeer :exec
INSERT INTO peers (id, node_id, name, is_self, status, created_at, updated_at)
VALUES ($1, $2, $2, true, 'local', $3, $3);

-- name: UpsertPeer :exec
-- A peer from PEERS: new rows start offline; known rows get their addresses
-- updated and are restored if they had been removed. Never touches the self row.
INSERT INTO peers (id, node_id, name, grpc_addr, nats_url, status, created_at, updated_at)
VALUES ($1, $2, $2, $3, $4, 'offline', $5, $5)
ON CONFLICT (node_id) DO UPDATE SET
    grpc_addr = EXCLUDED.grpc_addr, nats_url = EXCLUDED.nats_url, removed_at = NULL, updated_at = EXCLUDED.updated_at
WHERE NOT peers.is_self;

-- name: MarkMissingPeersRemoved :exec
-- Peers no longer in PEERS: kept (shares and history point at them), marked removed.
UPDATE peers SET removed_at = sqlc.arg(at), updated_at = sqlc.arg(at)
WHERE NOT is_self AND removed_at IS NULL AND NOT (node_id = ANY(sqlc.arg(keep)::text[]));

-- name: SetPeerProfile :execrows
-- Display profile of a peer. For this node it is its own data; for other nodes
-- it is temporary demo data (profile_is_demo), until PD (static profile) and
-- gRPC (live capacity) provide it.
UPDATE peers SET name = $2, city = $3, wilaya = $4, lat = $5, lng = $6, status = $7, latency_ms = $8, sync_progress = $9,
                 last_sync_at = $10, beds_free = $11, beds_total = $12, o_neg_units = $13, ventilators = $14,
                 shared_resources = $15, shared_workflows = $16, departments = $17, profile_is_demo = $18, updated_at = $19
WHERE node_id = $1 AND removed_at IS NULL;

-- name: GetNodeSettings :one
SELECT * FROM node_settings WHERE id;

-- name: UpsertNodeSettings :exec
INSERT INTO node_settings (id, hospital_name, node_id, share_by_default, offline_mode, updated_at)
VALUES (true, $1, $2, $3, $4, $5)
ON CONFLICT (id) DO UPDATE SET
    hospital_name = EXCLUDED.hospital_name, node_id = EXCLUDED.node_id,
    share_by_default = EXCLUDED.share_by_default, offline_mode = EXCLUDED.offline_mode, updated_at = EXCLUDED.updated_at;

-- name: LockAuditChain :exec
-- Serialises audit writers: the chain has one head, so appends take turns.
SELECT pg_advisory_xact_lock(7340042);

-- name: LastAuditHash :one
SELECT hash FROM audit_events ORDER BY id DESC LIMIT 1 FOR UPDATE;

-- name: InsertAuditEvent :exec
INSERT INTO audit_events (id, actor_id, actor_name, action, target, object_type, object_id, node_id, at, prev_hash, hash)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: ListAuditEvents :many
SELECT * FROM audit_events ORDER BY at DESC, id DESC LIMIT $1 OFFSET $2;

-- name: CountAuditEvents :one
SELECT count(*) FROM audit_events;

-- name: AuditChainPage :many
-- Walks the chain in append order (UUIDv7 ids are time-ordered), one page at a time.
SELECT * FROM audit_events WHERE id > sqlc.arg(after) ORDER BY id LIMIT sqlc.arg(page_size);

-- name: TruncatePlatform :exec
-- peers stay: they come from NODE_ID and PEERS, not from the demo seed.
TRUNCATE audit_events, inbox, outbox, node_settings;
