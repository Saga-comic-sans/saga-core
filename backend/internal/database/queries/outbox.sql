-- name: InsertOutboxEvent :exec
INSERT INTO outbox (event_id, aggregate, aggregate_id, version, hlc, type, schema_version, data, to_peer_ids, created_at)
VALUES (sqlc.arg(event_id), sqlc.arg(aggregate), sqlc.arg(aggregate_id), sqlc.arg(version), sqlc.arg(hlc), sqlc.arg(type), sqlc.arg(schema_version), sqlc.arg(data), sqlc.narg(to_peer_ids)::uuid[], sqlc.arg(created_at));

-- name: ResolveOutboxTargets :many
SELECT id, node_id, is_self FROM peers
WHERE node_id = ANY(sqlc.arg(node_ids)::text[]) AND removed_at IS NULL
LIMIT 500;

-- name: ListUnpublishedOutbox :many
SELECT o.event_id, o.aggregate, o.aggregate_id, o.version, o.hlc, o.type, o.schema_version, o.data, o.created_at,
       (o.to_peer_ids IS NULL)::boolean AS to_all,
       ARRAY(SELECT p.node_id FROM peers p WHERE p.id = ANY(o.to_peer_ids) ORDER BY p.node_id)::text[] AS to_nodes
FROM outbox o
WHERE o.published_at IS NULL
ORDER BY o.created_at, o.event_id
LIMIT sqlc.arg(batch_size)
FOR UPDATE OF o SKIP LOCKED;

-- name: MarkOutboxPublished :exec
UPDATE outbox SET published_at = sqlc.arg(published_at)::timestamptz WHERE event_id = ANY(sqlc.arg(event_ids)::uuid[]) AND published_at IS NULL;

-- name: OutboxStats :one
SELECT (SELECT count(*) FROM (SELECT 1 FROM outbox WHERE published_at IS NULL LIMIT 100000) capped)::bigint AS unpublished,
       coalesce(extract(epoch FROM (sqlc.arg(now)::timestamptz -
           (SELECT created_at FROM outbox WHERE published_at IS NULL ORDER BY created_at, event_id LIMIT 1))), 0)::float8 AS oldest_age_seconds;

-- name: InsertInboxIfAbsent :execrows
INSERT INTO inbox (event_id, origin_peer, type, hlc, applied_at)
VALUES (sqlc.arg(event_id), (SELECT id FROM peers WHERE node_id = sqlc.arg(origin_node) AND removed_at IS NULL AND NOT is_self), sqlc.arg(type), sqlc.arg(hlc), now())
ON CONFLICT (event_id) DO NOTHING;

-- name: DeletePublishedOutboxOlderThan :execrows
DELETE FROM outbox WHERE event_id IN (
    SELECT o.event_id FROM outbox o WHERE o.published_at < sqlc.arg(before)::timestamptz ORDER BY o.published_at LIMIT sqlc.arg(batch_size)
);

-- name: DeleteInboxOlderThan :execrows
DELETE FROM inbox WHERE event_id IN (
    SELECT i.event_id FROM inbox i WHERE i.applied_at < sqlc.arg(before)::timestamptz ORDER BY i.applied_at LIMIT sqlc.arg(batch_size)
);

-- name: MaxHLC :one
SELECT greatest(
    coalesce((SELECT max(hlc) FROM outbox), 0),
    coalesce((SELECT max(hlc) FROM inbox), 0)
)::bigint AS max_hlc;

-- name: ListenOutbox :exec
LISTEN outbox;

-- name: TryOutboxRelayLock :one
SELECT pg_try_advisory_lock(7340043);

-- name: InsertOutboxSend :exec
INSERT INTO outbox_sends (event_id, target, stream_seq) VALUES ($1, $2, $3)
ON CONFLICT (event_id, target) DO UPDATE SET stream_seq = EXCLUDED.stream_seq;

-- name: MarkSendsExpired :execrows
INSERT INTO outbox_expired (event_id, peer, expired_at)
SELECT s.event_id, sqlc.arg(peer)::text, sqlc.arg(at)::timestamptz FROM outbox_sends s
WHERE s.stream_seq BETWEEN sqlc.arg(from_seq)::bigint AND sqlc.arg(to_seq)::bigint
  AND s.target IN (sqlc.arg(peer)::text, 'all')
ON CONFLICT (event_id, peer) DO NOTHING;

-- name: CountExpiredFor :one
SELECT count(*) FROM outbox_expired WHERE peer = $1;
