-- name: ListPeers :many
SELECT * FROM peers WHERE removed_at IS NULL ORDER BY is_self DESC, name LIMIT 500;

-- name: GetPeer :one
SELECT * FROM peers WHERE id = $1;

-- name: RenameSelfPeer :execrows
UPDATE peers SET node_id = $1, status = 'local', removed_at = NULL, updated_at = $2 WHERE is_self;

-- name: InsertSelfPeer :exec
INSERT INTO peers (id, node_id, name, is_self, status, created_at, updated_at)
VALUES ($1, $2, $2, true, 'local', $3, $3);

-- name: UpsertPeer :exec
INSERT INTO peers (id, node_id, name, grpc_addr, nats_url, status, created_at, updated_at)
VALUES ($1, $2, $2, $3, $4, 'offline', $5, $5)
ON CONFLICT (node_id) DO UPDATE SET
    grpc_addr = EXCLUDED.grpc_addr, nats_url = EXCLUDED.nats_url, removed_at = NULL, updated_at = EXCLUDED.updated_at
WHERE NOT peers.is_self;

-- name: MarkMissingPeersRemoved :exec
UPDATE peers SET removed_at = sqlc.arg(at), updated_at = sqlc.arg(at)
WHERE NOT is_self AND removed_at IS NULL AND NOT (node_id = ANY(sqlc.arg(keep)::text[]));

-- name: SetPeerProfile :execrows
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
SELECT * FROM audit_events WHERE id > sqlc.arg(after) ORDER BY id LIMIT sqlc.arg(page_size);

-- name: TruncatePlatform :exec
TRUNCATE audit_events, inbox, outbox, node_settings;
