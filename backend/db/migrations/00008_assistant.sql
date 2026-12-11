-- Local assistant conversations. Never replicated (D-18).

-- +goose Up
CREATE TABLE assistant_threads (
    id          uuid PRIMARY KEY,
    staff_id    uuid NOT NULL REFERENCES staff(id),
    title       text NOT NULL,
    patient_id  uuid REFERENCES patients(id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX assistant_threads_staff ON assistant_threads (staff_id, updated_at DESC);

CREATE TABLE assistant_messages (
    id          uuid PRIMARY KEY,
    thread_id   uuid NOT NULL REFERENCES assistant_threads(id) ON DELETE CASCADE,
    role        text NOT NULL CHECK (role IN ('user','assistant')),
    text        text NOT NULL,
    sources     jsonb NOT NULL DEFAULT '[]',             -- [{kind,id,label,sub}]
    at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX assistant_messages_thread ON assistant_messages (thread_id, at);

-- +goose Down
DROP TABLE assistant_messages;
DROP TABLE assistant_threads;
