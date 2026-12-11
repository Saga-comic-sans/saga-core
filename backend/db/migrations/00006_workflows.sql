-- Workflows: definitions built in the builder, runs (requests between
-- hospitals) and each target's answer.

-- +goose Up
CREATE TABLE workflows (
    id               uuid PRIMARY KEY,
    home_peer_id     uuid NOT NULL REFERENCES peers(id), -- defining hospital
    code             text NOT NULL,                      -- WF-014
    title            text NOT NULL,
    description      text NOT NULL DEFAULT '',
    danger           text NOT NULL CHECK (danger IN ('low','medium','high','critical')),
    resource         text NOT NULL DEFAULT '',
    resource_type    text NOT NULL CHECK (resource_type IN ('bed','equipment','blood','pharmacy','records','staff')),
    targets          uuid[],                             -- NULL = all hospitals
    nearest_first    boolean NOT NULL DEFAULT true,
    max_responders   integer NOT NULL DEFAULT 3 CHECK (max_responders IN (1,2,3,5)),
    roles            text[] NOT NULL DEFAULT '{}',
    fields           jsonb NOT NULL DEFAULT '[]',        -- [{id,label,type,required,options}]
    response_minutes integer NOT NULL CHECK (response_minutes > 0),
    escalate         boolean NOT NULL DEFAULT false,
    escalate_to      text NOT NULL DEFAULT 'Network coordinator',
    notify_sms       boolean NOT NULL DEFAULT false,
    banner           boolean NOT NULL DEFAULT false CHECK (NOT banner OR danger = 'critical'),
    nodes            jsonb NOT NULL DEFAULT '[]',        -- canvas [{id,kind,x,y}]
    status           text NOT NULL DEFAULT 'draft' CHECK (status IN ('active','draft','archived')),
    version          integer NOT NULL DEFAULT 0,         -- published version
    defined_by       text NOT NULL,
    published_at     timestamptz,
    hlc              bigint NOT NULL DEFAULT 0,
    last_synced_at   timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (home_peer_id, code)
);

CREATE TABLE workflow_runs (
    id                 uuid PRIMARY KEY,
    workflow_id        uuid NOT NULL REFERENCES workflows(id),
    workflow_version   integer NOT NULL,
    from_peer_id       uuid NOT NULL REFERENCES peers(id),
    to_peer_ids        uuid[] NOT NULL,
    launched_by        uuid REFERENCES staff(id),
    patient_id         uuid REFERENCES patients(id),
    parent_id          uuid REFERENCES workflow_runs(id),  -- forwarded from
    title              text NOT NULL,
    detail             text NOT NULL DEFAULT '',
    danger             text NOT NULL CHECK (danger IN ('low','medium','high','critical')),
    "values"           jsonb NOT NULL DEFAULT '{}',
    status             text NOT NULL DEFAULT 'pending' CHECK (status IN ('queued','pending','accepted','declined','fulfilled','expired','escalated','cancelled')),
    legal_basis        text NOT NULL DEFAULT 'care_team',
    due_at             timestamptz NOT NULL,
    escalated_at       timestamptz,
    hlc                bigint NOT NULL DEFAULT 0,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX workflow_runs_open ON workflow_runs (due_at) WHERE status IN ('queued','pending');
CREATE INDEX workflow_runs_from ON workflow_runs (from_peer_id, created_at DESC);
-- direction (incoming/outgoing) = from_peer_id vs this node's peer id.

-- One answer per target hospital.
CREATE TABLE run_responses (
    run_id        uuid NOT NULL REFERENCES workflow_runs(id),
    peer_id       uuid NOT NULL REFERENCES peers(id),
    decision      text NOT NULL CHECK (decision IN ('accepted','declined','fulfilled','no_answer')),
    reason        text,
    responder     text NOT NULL,
    answered_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (run_id, peer_id),
    CHECK (decision <> 'declined' OR coalesce(reason, '') <> '')
);

-- +goose Down
DROP TABLE run_responses;
DROP TABLE workflow_runs;
DROP TABLE workflows;
