-- name: ListNotificationsFor :many
(SELECT * FROM notifications WHERE staff_id = @staff_id::uuid ORDER BY at DESC LIMIT @lim::int)
UNION ALL
(SELECT * FROM notifications WHERE staff_id IS NULL ORDER BY at DESC LIMIT @lim::int)
ORDER BY at DESC
LIMIT @lim::int;

-- name: InsertNotification :exec
INSERT INTO notifications (id, staff_id, kind, channel, title, body, href, run_id, at, read_at)
VALUES ($1, $2, $3, 'in_app', $4, $5, $6, $7, $8, $9);

-- name: MarkNotificationsRead :execrows
UPDATE notifications SET read_at = @read_at
WHERE read_at IS NULL
  AND (staff_id = @staff_id::uuid OR staff_id IS NULL)
  AND (cardinality(@ids::uuid[]) = 0 OR id = ANY(@ids::uuid[]));

-- name: PublishEvent :exec
SELECT pg_notify('saga_events', @payload::text);

-- name: TruncateNotifications :exec
TRUNCATE notifications;

-- name: ListenEvents :exec
LISTEN saga_events;
