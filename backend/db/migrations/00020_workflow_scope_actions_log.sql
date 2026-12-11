-- Workflows inside the hospital as well as between hospitals, action steps
-- that change this node's entities, and a log of everything a run did.

-- +goose Up
ALTER TABLE workflows
    ADD COLUMN scope   text  NOT NULL DEFAULT 'external' CHECK (scope IN ('external', 'internal', 'both')),
    ADD COLUMN actions jsonb NOT NULL DEFAULT '[]'; -- [{id,on,kind,...}]

-- internal: this hospital's own executors are asked too (scope internal or both).
ALTER TABLE workflow_runs ADD COLUMN internal boolean NOT NULL DEFAULT false;

-- One line per thing that happened to a run on this node.
CREATE TABLE run_events (
    id        uuid PRIMARY KEY,
    run_id    uuid NOT NULL REFERENCES workflow_runs(id) ON DELETE CASCADE,
    at        timestamptz NOT NULL,
    kind      text NOT NULL,           -- launched, sent, delivered, received, accepted, declined, asked_next, cancelled, escalated, expired, fulfilled, action, action_failed, action_skipped
    hospital  text NOT NULL DEFAULT '', -- the other hospital concerned, by name
    actor     text NOT NULL DEFAULT '',
    message   text NOT NULL
);
CREATE INDEX run_events_run ON run_events (run_id, at, id);

-- +goose Down
DROP TABLE run_events;
ALTER TABLE workflow_runs DROP COLUMN internal;
ALTER TABLE workflows DROP COLUMN actions, DROP COLUMN scope;
