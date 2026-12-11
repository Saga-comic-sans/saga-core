-- Resources: beds, equipment, blood bank, pharmacy; loans to other hospitals.

-- +goose Up
CREATE TABLE resources (
    id             uuid PRIMARY KEY,
    home_peer_id   uuid NOT NULL REFERENCES peers(id),
    department_id  text NOT NULL REFERENCES departments(id),
    code           text NOT NULL,                        -- VEN-ICU-02
    name           text NOT NULL,
    sub            text NOT NULL DEFAULT '',
    type           text NOT NULL CHECK (type IN ('bed','equipment','blood','pharmacy')),
    "group"        text NOT NULL DEFAULT '',
    location       text NOT NULL DEFAULT '',
    status         text NOT NULL DEFAULT 'available' CHECK (status IN ('available','in-use','maintenance','reserved','low','ready','on-loan')),
    quantity       integer CHECK (quantity >= 0),        -- NULL for unit resources (one bed, one device)
    threshold      integer CHECK (threshold >= 0),       -- safety stock
    shared         boolean NOT NULL DEFAULT false,
    occupant_id    uuid REFERENCES patients(id),
    lot            text,
    expires_on     date,
    version        integer NOT NULL DEFAULT 1,
    hlc            bigint NOT NULL DEFAULT 0,
    last_synced_at timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (home_peer_id, code)
);
CREATE INDEX resources_department ON resources (department_id, type);
-- level and levelLabel are computed by the API from quantity/threshold/status.

CREATE TABLE loans (
    id           uuid PRIMARY KEY,
    resource_id  uuid NOT NULL REFERENCES resources(id),
    to_peer_id   uuid NOT NULL REFERENCES peers(id),
    quantity     integer NOT NULL DEFAULT 1 CHECK (quantity > 0),
    run_id       uuid,                                   -- workflow run that asked for it
    since        timestamptz NOT NULL DEFAULT now(),
    due_at       timestamptz,
    returned_at  timestamptz
);
CREATE INDEX loans_open ON loans (resource_id) WHERE returned_at IS NULL;

-- +goose Down
DROP TABLE loans;
DROP TABLE resources;
