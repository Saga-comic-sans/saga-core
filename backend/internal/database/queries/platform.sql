-- Platform module: peers (hospitals), node settings, audit log.

-- name: ListPeers :many
SELECT * FROM peers ORDER BY is_self DESC, name LIMIT 500;

-- name: GetPeer :one
SELECT * FROM peers WHERE id = $1;

-- name: InsertPeer :exec
INSERT INTO peers (id, node_id, name, city, wilaya, lat, lng, is_self, status, latency_ms, sync_progress, last_sync_at,
                   beds_free, beds_total, o_neg_units, ventilators, shared_resources, shared_workflows, departments)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19);

-- name: GetNodeSettings :one
SELECT * FROM node_settings WHERE id;

-- name: UpsertNodeSettings :exec
INSERT INTO node_settings (id, hospital_name, node_id, sync_interval_sec, share_by_default, offline_mode, updated_at)
VALUES (true, $1, $2, $3, $4, $5, $6)
ON CONFLICT (id) DO UPDATE SET
    hospital_name = EXCLUDED.hospital_name, node_id = EXCLUDED.node_id, sync_interval_sec = EXCLUDED.sync_interval_sec,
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
TRUNCATE audit_events, inbox, outbox, node_settings, peers CASCADE;
