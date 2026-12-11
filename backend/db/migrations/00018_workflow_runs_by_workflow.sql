-- Workflows over the network: run counts per definition and lookups of a
-- run's answers.

-- +goose Up
CREATE INDEX workflow_runs_workflow ON workflow_runs (workflow_id);
CREATE INDEX workflows_updated ON workflows (updated_at DESC);

-- +goose Down
DROP INDEX workflows_updated;
DROP INDEX workflow_runs_workflow;
