-- Records module: versions, activity, comments, vitals, medications, files,
-- shares, plus the notification and outbox rows their writes leave. Every list
-- is per patient, bounded, and backed by a patient index or unique key.

-- name: ListRecordVersions :many
SELECT * FROM record_versions WHERE patient_id = $1 ORDER BY number DESC LIMIT 100;

-- name: GetLiveVersion :one
SELECT * FROM record_versions WHERE patient_id = $1 ORDER BY number DESC LIMIT 1;

-- name: GetRecordVersion :one
SELECT * FROM record_versions WHERE id = $1 AND patient_id = $2;

-- name: InsertRecordVersion :exec
INSERT INTO record_versions (id, patient_id, origin_peer_id, number, html, summary, author_id, author_name, restored_from, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: SignRecordVersion :execrows
-- Optimistic lock: 0 rows means the version changed since it was read.
UPDATE record_versions SET signed_by_id = $2, signed_at = $3, version = version + 1 WHERE id = $1 AND version = $4;

-- name: ListRecordEvents :many
SELECT * FROM record_events WHERE patient_id = $1 ORDER BY at DESC, id DESC LIMIT 50;

-- name: InsertRecordEvent :exec
INSERT INTO record_events (id, patient_id, kind, actor_name, text, meta, at) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ListComments :many
SELECT * FROM comments WHERE patient_id = $1 ORDER BY at DESC, id DESC LIMIT 500;

-- name: GetComment :one
SELECT * FROM comments WHERE id = $1 AND patient_id = $2;

-- name: InsertComment :exec
INSERT INTO comments (id, patient_id, parent_id, section, author_id, author_name, body, mentions, at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: SetCommentResolved :exec
UPDATE comments SET resolved = $2 WHERE id = $1;

-- name: ListLatestVitals :many
-- The latest reading per label, in the order the labels were first recorded.
SELECT v.id, v.patient_id, v.label, v.value, v.unit, v.range, v.state, v.taken_at, v.taken_by
FROM (
    SELECT DISTINCT ON (label) *, first_value(id) OVER (PARTITION BY label ORDER BY taken_at, id) AS first_id
    FROM vitals WHERE patient_id = $1
    ORDER BY label, taken_at DESC, id DESC
) v
ORDER BY v.first_id
LIMIT 50;

-- name: InsertVital :exec
INSERT INTO vitals (id, patient_id, label, value, unit, range, state, taken_at, taken_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: ListActiveMedications :many
SELECT * FROM medications WHERE patient_id = $1 AND stopped_at IS NULL ORDER BY since, id LIMIT 100;

-- name: ActiveMedicationByName :one
SELECT * FROM medications WHERE patient_id = $1 AND stopped_at IS NULL AND lower(name) = lower(sqlc.arg(name)) LIMIT 1 FOR UPDATE;

-- name: StopMedication :exec
UPDATE medications SET stopped_at = $2 WHERE id = $1;

-- name: InsertMedication :exec
INSERT INTO medications (id, patient_id, name, dose, frequency, prescribed_by, since) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ListFiles :many
SELECT * FROM files WHERE patient_id = $1 ORDER BY uploaded_at DESC LIMIT 200;

-- name: GetFile :one
SELECT * FROM files WHERE id = $1;

-- name: InsertFile :exec
INSERT INTO files (id, patient_id, name, mime, size, sha256, path, uploaded_by, uploaded_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: ListActiveShares :many
SELECT * FROM shares
WHERE patient_id = ANY(sqlc.arg(patient_ids)::uuid[]) AND revoked_at IS NULL AND expires_at > sqlc.arg(now)
ORDER BY granted_at
LIMIT 1000;

-- name: GetShare :one
SELECT * FROM shares WHERE id = $1 AND patient_id = $2 FOR UPDATE;

-- name: InsertShare :exec
INSERT INTO shares (id, patient_id, peer_id, purpose, granted_by, granted_at, expires_at) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: RevokeShare :exec
UPDATE shares SET revoked_at = $2 WHERE id = $1;

-- name: InsertNotification :exec
INSERT INTO notifications (id, staff_id, kind, title, body, href, at) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: InsertOutbox :exec
INSERT INTO outbox (event_id, aggregate, aggregate_id, version, hlc, type, schema_version, data, to_peer_ids, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);
