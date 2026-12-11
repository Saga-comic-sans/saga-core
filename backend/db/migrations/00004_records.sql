-- Patient record: versions, activity, comments, vitals, medications, files,
-- shares with other hospitals, access requests.

-- +goose Up
CREATE TABLE record_versions (
    id            uuid PRIMARY KEY,
    patient_id    uuid NOT NULL REFERENCES patients(id),
    home_peer_id  uuid NOT NULL REFERENCES peers(id),
    number        integer NOT NULL,                      -- v15
    html          text NOT NULL,
    summary       text NOT NULL DEFAULT '',
    author_id     uuid REFERENCES staff(id),
    author_name   text NOT NULL,
    signed_by_id  uuid REFERENCES staff(id),
    signed_at     timestamptz,                           -- signed = locked
    restored_from uuid REFERENCES record_versions(id),
    sync_state    text NOT NULL DEFAULT 'local' CHECK (sync_state IN ('local','replicated','pending','returned')),
    hlc           bigint NOT NULL DEFAULT 0,
    last_synced_at timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (patient_id, number)
);
-- live version = highest number

-- Record "Activity" items.
CREATE TABLE record_events (
    id          uuid PRIMARY KEY,
    patient_id  uuid NOT NULL REFERENCES patients(id),
    kind        text NOT NULL CHECK (kind IN ('edit','lab','share','sync','admit','comment','transfer')),
    actor_name  text NOT NULL,
    text        text NOT NULL,
    meta        text,
    at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX record_events_patient ON record_events (patient_id, at DESC);

CREATE TABLE comments (
    id          uuid PRIMARY KEY,
    patient_id  uuid NOT NULL REFERENCES patients(id),
    parent_id   uuid REFERENCES comments(id),            -- replies
    section     text NOT NULL DEFAULT 'Clinical notes',
    author_id   uuid REFERENCES staff(id),
    author_name text NOT NULL,
    body        text NOT NULL,
    mentions    uuid[] NOT NULL DEFAULT '{}',
    resolved    boolean NOT NULL DEFAULT false,
    at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX comments_patient ON comments (patient_id, at DESC);

CREATE TABLE vitals (
    id          uuid PRIMARY KEY,
    patient_id  uuid NOT NULL REFERENCES patients(id),
    label       text NOT NULL,                           -- Heart rate
    value       text NOT NULL,
    unit        text NOT NULL DEFAULT '',
    range       text NOT NULL DEFAULT '',
    state       text NOT NULL DEFAULT 'normal' CHECK (state IN ('normal','watch','critical')),
    taken_at    timestamptz NOT NULL DEFAULT now(),
    taken_by    uuid REFERENCES staff(id)
);
CREATE INDEX vitals_patient ON vitals (patient_id, taken_at DESC);

CREATE TABLE medications (
    id             uuid PRIMARY KEY,
    patient_id     uuid NOT NULL REFERENCES patients(id),
    name           text NOT NULL,
    dose           text NOT NULL,
    frequency      text NOT NULL,
    prescribed_by  text NOT NULL,
    since          date NOT NULL,
    stopped_at     timestamptz
);

CREATE TABLE files (
    id           uuid PRIMARY KEY,
    patient_id   uuid NOT NULL REFERENCES patients(id),
    name         text NOT NULL,
    mime         text NOT NULL,
    size         bigint NOT NULL,
    sha256       bytea NOT NULL,
    path         text NOT NULL,                          -- on the node's disk
    uploaded_by  uuid REFERENCES staff(id),
    uploaded_at  timestamptz NOT NULL DEFAULT now()
);

-- Read-only share of a record with another hospital (D-16, D-24).
CREATE TABLE shares (
    id           uuid PRIMARY KEY,
    patient_id   uuid NOT NULL REFERENCES patients(id),
    peer_id      uuid NOT NULL REFERENCES peers(id),
    mode         text NOT NULL DEFAULT 'read_only' CHECK (mode IN ('read_only')),
    purpose      text NOT NULL,
    legal_basis  text NOT NULL DEFAULT 'care_team' CHECK (legal_basis IN ('care_team','consent','legal_duty','public_interest')),
    granted_by   uuid REFERENCES staff(id),
    granted_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    revoked_at   timestamptz
);
CREATE INDEX shares_active ON shares (patient_id, peer_id) WHERE revoked_at IS NULL;

-- Request for a record held by another node (⌘K "Request access").
CREATE TABLE access_requests (
    id              uuid PRIMARY KEY,
    patient_ref     text NOT NULL,                       -- patient id or MRN at the holder
    holder_peer_id  uuid NOT NULL REFERENCES peers(id),
    requested_by    uuid REFERENCES staff(id),
    reason          text NOT NULL,
    status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','queued','granted','denied')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    answered_at     timestamptz
);

-- +goose Down
DROP TABLE access_requests;
DROP TABLE shares;
DROP TABLE files;
DROP TABLE medications;
DROP TABLE vitals;
DROP TABLE comments;
DROP TABLE record_events;
DROP TABLE record_versions;
