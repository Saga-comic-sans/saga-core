-- A department can be closed (no staff, equipment down, evacuated): it takes no new patients, everything else keeps working.

-- +goose Up
ALTER TABLE departments
    ADD COLUMN closed_at     timestamptz,
    ADD COLUMN closed_reason text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE departments
    DROP COLUMN closed_reason,
    DROP COLUMN closed_at;
