-- Federated learning (docs/federated-learning.md): hospitals train a shared
-- model on their own data; only model parameters travel. A training is a
-- workflow run with resource_type 'model'; its session has the run's id, the
-- same on every node. origin_peer_id NULL = this node coordinates (ADR-005).

-- +goose Up
ALTER TABLE workflows DROP CONSTRAINT workflows_resource_type_check;
ALTER TABLE workflows ADD CONSTRAINT workflows_resource_type_check
    CHECK (resource_type IN ('bed','equipment','blood','pharmacy','records','staff','model'));

-- What each hospital can train: this node's own rows and those received in
-- fl.capabilities.published. One row per hospital, task and model kind.
CREATE TABLE fl_capabilities (
    peer_id          uuid NOT NULL REFERENCES peers(id),
    task             text NOT NULL,
    model_kind       text NOT NULL CHECK (model_kind IN ('mlp','random_forest')),
    trainer_version  text NOT NULL,
    n_samples        integer NOT NULL CHECK (n_samples >= 0),
    published_at     timestamptz NOT NULL,
    PRIMARY KEY (peer_id, task, model_kind)
);

-- One training session per training run.
CREATE TABLE fl_sessions (
    id               uuid PRIMARY KEY REFERENCES workflow_runs(id),
    origin_peer_id   uuid REFERENCES peers(id),          -- NULL: this node coordinates
    task             text NOT NULL,
    model_kind       text NOT NULL CHECK (model_kind IN ('mlp','random_forest')),
    protocol         text NOT NULL CHECK (protocol IN ('fedavg','ensemble_merge')),
    hyperparams      jsonb NOT NULL DEFAULT '{}',
    rounds           integer NOT NULL CHECK (rounds > 0),
    current_round    integer NOT NULL DEFAULT 1,
    min_participants integer NOT NULL DEFAULT 2,
    round_timeout_s  integer NOT NULL DEFAULT 180,
    round_deadline   timestamptz,
    retried          boolean NOT NULL DEFAULT false,     -- the current round was given a second deadline
    trainer_version  text NOT NULL,
    status           text NOT NULL CHECK (status IN ('training','completed','failed')),
    failure_reason   text,
    local_round      integer NOT NULL DEFAULT 0,         -- last round this node trained
    local_done       boolean NOT NULL DEFAULT false,     -- predictions and comparison done here
    comparison       jsonb NOT NULL DEFAULT '{}',        -- this node: alone vs federated
    version          bigint NOT NULL DEFAULT 1,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX fl_sessions_open ON fl_sessions (status, updated_at DESC);

-- Participants of a session (coordinator: from the run's accepts; participants:
-- from fl.session.started). The coordinator is one of them.
CREATE TABLE fl_participants (
    session_id       uuid NOT NULL REFERENCES fl_sessions(id),
    peer_id          uuid NOT NULL REFERENCES peers(id),
    n_samples        integer,
    last_round       integer NOT NULL DEFAULT 0,
    PRIMARY KEY (session_id, peer_id)
);

-- Global model versions (round = the round that produced it; the final model
-- is_final). Coordinator: its own; participants: received, read-only.
CREATE TABLE fl_models (
    id               uuid PRIMARY KEY,
    session_id       uuid NOT NULL REFERENCES fl_sessions(id),
    origin_peer_id   uuid REFERENCES peers(id),
    round            integer NOT NULL,
    blob             jsonb NOT NULL,
    metrics          jsonb NOT NULL DEFAULT '{}',
    is_final         boolean NOT NULL DEFAULT false,
    created_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (session_id, round)
);

-- Updates received by the coordinator, its own included.
CREATE TABLE fl_updates (
    session_id       uuid NOT NULL REFERENCES fl_sessions(id),
    round            integer NOT NULL,
    peer_id          uuid NOT NULL REFERENCES peers(id),
    blob             jsonb,
    n_samples        integer NOT NULL,
    metrics          jsonb NOT NULL DEFAULT '{}',
    received_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (session_id, round, peer_id)
);

-- Trainer jobs run by this node.
CREATE TABLE fl_jobs (
    id               uuid PRIMARY KEY,
    session_id       uuid REFERENCES fl_sessions(id),
    command          text NOT NULL CHECK (command IN ('info','train','aggregate','evaluate','predict')),
    status           text NOT NULL CHECK (status IN ('running','ok','failed','timeout')),
    exit_code        integer,
    log_tail         text NOT NULL DEFAULT '',
    error            text NOT NULL DEFAULT '',
    started_at       timestamptz NOT NULL,
    finished_at      timestamptz
);
CREATE INDEX fl_jobs_session ON fl_jobs (session_id, started_at DESC);

-- Synthetic training rows of this hospital. Never sent.
CREATE TABLE fl_samples (
    id               uuid PRIMARY KEY,
    task             text NOT NULL,
    split            text NOT NULL CHECK (split IN ('train','holdout','network_test')),
    age              real NOT NULL,
    sex              text NOT NULL CHECK (sex IN ('F','M')),
    department_id    text NOT NULL,
    heart_rate       real NOT NULL,
    systolic_bp      real NOT NULL,
    spo2             real NOT NULL,
    temperature      real NOT NULL,
    resp_rate        real NOT NULL,
    label            boolean NOT NULL
);
CREATE INDEX fl_samples_task_split ON fl_samples (task, split);

-- Scores of this hospital's own patients from a final federated model.
CREATE TABLE fl_predictions (
    patient_id       uuid NOT NULL REFERENCES patients(id) ON DELETE CASCADE,
    task             text NOT NULL,
    model_id         uuid NOT NULL REFERENCES fl_models(id),
    session_id       uuid NOT NULL REFERENCES fl_sessions(id),
    score            real NOT NULL CHECK (score BETWEEN 0 AND 1),
    computed_at      timestamptz NOT NULL,
    PRIMARY KEY (patient_id, task)
);

-- +goose Down
DROP TABLE fl_predictions;
DROP TABLE fl_samples;
DROP TABLE fl_jobs;
DROP TABLE fl_updates;
DROP TABLE fl_models;
DROP TABLE fl_participants;
DROP TABLE fl_sessions;
DROP TABLE fl_capabilities;
UPDATE notifications SET run_id = NULL WHERE run_id IN (SELECT r.id FROM workflow_runs r JOIN workflows w ON w.id = r.workflow_id WHERE w.resource_type = 'model');
DELETE FROM run_events WHERE run_id IN (SELECT r.id FROM workflow_runs r JOIN workflows w ON w.id = r.workflow_id WHERE w.resource_type = 'model');
DELETE FROM run_responses WHERE run_id IN (SELECT r.id FROM workflow_runs r JOIN workflows w ON w.id = r.workflow_id WHERE w.resource_type = 'model');
DELETE FROM workflow_runs WHERE workflow_id IN (SELECT id FROM workflows WHERE resource_type = 'model');
DELETE FROM workflows WHERE resource_type = 'model';
ALTER TABLE workflows DROP CONSTRAINT workflows_resource_type_check;
ALTER TABLE workflows ADD CONSTRAINT workflows_resource_type_check
    CHECK (resource_type IN ('bed','equipment','blood','pharmacy','records','staff'));
