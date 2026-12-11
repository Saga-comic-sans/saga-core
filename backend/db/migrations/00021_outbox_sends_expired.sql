-- +goose Up
CREATE TABLE outbox_sends (
    event_id    uuid NOT NULL REFERENCES outbox(event_id) ON DELETE CASCADE,
    target      text NOT NULL,
    stream_seq  bigint NOT NULL,
    PRIMARY KEY (event_id, target)
);
CREATE INDEX outbox_sends_seq ON outbox_sends (stream_seq);

CREATE TABLE outbox_expired (
    event_id    uuid NOT NULL REFERENCES outbox(event_id) ON DELETE CASCADE,
    peer        text NOT NULL,
    expired_at  timestamptz NOT NULL,
    PRIMARY KEY (event_id, peer)
);

-- +goose Down
DROP TABLE outbox_expired;
DROP TABLE outbox_sends;
