-- Nearest-first runs ask the closest hospitals first; the others wait here
-- and are asked one by one when an asked hospital declines.

-- +goose Up
ALTER TABLE workflow_runs ADD COLUMN waiting_peer_ids uuid[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE workflow_runs DROP COLUMN waiting_peer_ids;
