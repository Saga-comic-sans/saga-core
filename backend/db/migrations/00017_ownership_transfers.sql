-- +goose Up
CREATE TABLE ownership_transfers (
    pd_index    bigint PRIMARY KEY,
    from_node   text NOT NULL,
    to_node     text NOT NULL,
    rows_moved  integer NOT NULL,
    applied_at  timestamptz NOT NULL
);

-- +goose Down
DROP TABLE ownership_transfers;
