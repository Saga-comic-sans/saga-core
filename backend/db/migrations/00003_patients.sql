-- Patients and the per-department patient schema (custom columns).

-- +goose Up
CREATE TABLE patients (
    id              uuid PRIMARY KEY,
    home_peer_id    uuid NOT NULL REFERENCES peers(id),  -- single writer
    mrn             text NOT NULL,                       -- 0042-7781
    nin             text,                                -- national id, cross-peer matching key
    first_name      text NOT NULL,
    last_name       text NOT NULL,
    sex             text NOT NULL CHECK (sex IN ('F','M')),
    dob             date NOT NULL,
    blood_type      text NOT NULL DEFAULT '',
    phone           text NOT NULL DEFAULT '',
    wilaya          text NOT NULL DEFAULT '',
    allergies       text[] NOT NULL DEFAULT '{}',
    identity_status text NOT NULL DEFAULT 'verified' CHECK (identity_status IN ('provisional','verified','disputed')),
    merged_into_id  uuid REFERENCES patients(id),
    -- current stay (ponytail: one stay per patient; split into episodes when a patient spans departments)
    department_id   text NOT NULL REFERENCES departments(id),
    ward            text NOT NULL DEFAULT '',
    bed             text,
    attending_id    uuid REFERENCES staff(id),
    status          text NOT NULL DEFAULT 'admitted' CHECK (status IN ('admitted','critical','observation','outpatient','discharged','transfer')),
    admitted_at     timestamptz NOT NULL DEFAULT now(),
    discharged_at   timestamptz,
    reason          text NOT NULL DEFAULT '',
    diagnosis_code  text NOT NULL DEFAULT '',
    diagnosis_label text NOT NULL DEFAULT 'Pending diagnosis',
    custom          jsonb NOT NULL DEFAULT '{}',         -- values of custom columns, keyed by column key
    version         integer NOT NULL DEFAULT 1,
    hlc             bigint NOT NULL DEFAULT 0,
    last_synced_at  timestamptz,                         -- replicas only
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (home_peer_id, mrn)
);
CREATE INDEX patients_department ON patients (department_id, status);
CREATE INDEX patients_name ON patients (lower(last_name), lower(first_name));
CREATE INDEX patients_nin ON patients (nin) WHERE nin IS NOT NULL;

-- Patient schema of a department: built-in and custom columns.
CREATE TABLE patient_columns (
    department_id       text NOT NULL REFERENCES departments(id),
    key                 text NOT NULL,                   -- mrn, cnas
    label               text NOT NULL,
    type                text NOT NULL CHECK (type IN ('text','number','date','select','person','file','checkbox')),
    built_in            boolean NOT NULL DEFAULT false,
    visible             boolean NOT NULL DEFAULT true,
    required            boolean NOT NULL DEFAULT false,
    share_with_network  boolean NOT NULL DEFAULT false,
    format              text,                            -- ## #### #### ##
    options             text[],
    position            integer NOT NULL DEFAULT 0,
    created_at          timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (department_id, key)
);

-- +goose Down
DROP TABLE patient_columns;
DROP TABLE patients;
