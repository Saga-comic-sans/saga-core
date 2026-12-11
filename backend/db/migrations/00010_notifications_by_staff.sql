-- Backs the notification list: a member's own rows plus node-wide ones
-- (staff_id IS NULL), newest first. notifications_unread only covers unread rows.

-- +goose Up
CREATE INDEX notifications_staff_at ON notifications (staff_id, at DESC);

-- +goose Down
DROP INDEX notifications_staff_at;
