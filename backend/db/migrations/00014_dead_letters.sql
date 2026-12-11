-- +goose Up
CREATE TABLE dead_letters (
    id          uuid PRIMARY KEY,
    origin_node text NOT NULL,
    subject     text NOT NULL,
    stream_seq  bigint NOT NULL,
    deliveries  integer NOT NULL,
    reason      text NOT NULL,
    data        bytea NOT NULL,
    failed_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX dead_letters_failed_at ON dead_letters (failed_at DESC);

-- +goose Down
DROP TABLE dead_letters;
