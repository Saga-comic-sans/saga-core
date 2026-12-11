-- +goose Up
CREATE TABLE notifications (
    id          uuid PRIMARY KEY,
    staff_id    uuid REFERENCES staff(id),               -- NULL = everyone on this node
    kind        text NOT NULL CHECK (kind IN ('request','alert','record','sync','system')),
    channel     text NOT NULL DEFAULT 'in_app' CHECK (channel IN ('in_app','sms','banner')),
    title       text NOT NULL,
    body        text NOT NULL DEFAULT '',
    href        text,
    run_id      uuid REFERENCES workflow_runs(id),
    at          timestamptz NOT NULL DEFAULT now(),
    read_at     timestamptz
);
CREATE INDEX notifications_unread ON notifications (staff_id, at DESC) WHERE read_at IS NULL;

-- +goose Down
DROP TABLE notifications;
