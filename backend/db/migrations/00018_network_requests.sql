-- Network requests (ADR-007). A run is launched on one node (from_peer_id = that
-- node) and sent to its targets (run.created), which store it with the same id and
-- from_peer_id = the sender. Answers travel back (run.answered).
-- max_responders: copied from the definition at launch (first N to accept).
-- version: local optimistic-locking counter (ADR-005).

-- +goose Up
ALTER TABLE workflow_runs
    ADD COLUMN max_responders integer NOT NULL DEFAULT 3 CHECK (max_responders IN (1,2,3,5)),
    ADD COLUMN version bigint NOT NULL DEFAULT 1;
CREATE INDEX workflow_runs_created ON workflow_runs (created_at DESC, id DESC);
CREATE INDEX workflow_runs_workflow ON workflow_runs (workflow_id);

-- +goose Down
DROP INDEX workflow_runs_workflow;
DROP INDEX workflow_runs_created;
ALTER TABLE workflow_runs DROP COLUMN version, DROP COLUMN max_responders;
