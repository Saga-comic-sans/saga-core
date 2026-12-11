-- name: InsertDeadLetter :exec
INSERT INTO dead_letters (id, origin_node, subject, stream_seq, deliveries, reason, data, failed_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ListDeadLetters :many
SELECT * FROM dead_letters ORDER BY failed_at DESC LIMIT $1;
