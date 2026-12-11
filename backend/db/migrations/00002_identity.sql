-- Identity: departments, configurable roles, staff, invites, credentials,
-- sessions, preferences.

-- +goose Up
CREATE TABLE departments (
    id          text PRIMARY KEY,                        -- cardiology (slug used by the web app)
    name        text NOT NULL,
    head        text NOT NULL DEFAULT '',
    beds        integer NOT NULL DEFAULT 0,
    floor       text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- Configurable roles (D-23). The web app shows the names; permissions come later.
CREATE TABLE roles (
    id           uuid PRIMARY KEY,
    name         text NOT NULL UNIQUE,                   -- Attending physician, Head of blood bank, ...
    permissions  jsonb NOT NULL DEFAULT '[]',            -- [{action, object_type, scope}]
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE staff (
    id              uuid PRIMARY KEY,
    name            text NOT NULL,
    title           text NOT NULL DEFAULT '',
    email           text NOT NULL,
    phone           text NOT NULL DEFAULT '',
    role_id         uuid NOT NULL REFERENCES roles(id),
    department_id   text NOT NULL REFERENCES departments(id),
    shift           text NOT NULL DEFAULT 'off' CHECK (shift IN ('on-shift','on-call','off')),
    network_admin   boolean NOT NULL DEFAULT false,
    home_peer_id    uuid REFERENCES peers(id),           -- set for guests from another peer
    guest_until     timestamptz,
    last_active_at  timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    removed_at      timestamptz
);
CREATE UNIQUE INDEX staff_email ON staff (lower(email)) WHERE removed_at IS NULL;

CREATE TABLE credentials (
    staff_id        uuid PRIMARY KEY REFERENCES staff(id),
    password_hash   text NOT NULL,                       -- argon2id
    password_set_at timestamptz NOT NULL DEFAULT now()
);

-- Second factor: WebAuthn security key or TOTP app.
CREATE TABLE second_factors (
    id          uuid PRIMARY KEY,
    staff_id    uuid NOT NULL REFERENCES staff(id),
    kind        text NOT NULL CHECK (kind IN ('webauthn','totp')),
    label       text NOT NULL DEFAULT '',
    secret      bytea NOT NULL,                          -- WebAuthn credential or encrypted TOTP seed
    created_at  timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz
);

CREATE TABLE sessions (
    id            uuid PRIMARY KEY,
    staff_id      uuid NOT NULL REFERENCES staff(id),
    token_hash    bytea NOT NULL UNIQUE,
    device        text NOT NULL DEFAULT '',
    second_factor boolean NOT NULL DEFAULT false,        -- record access needs true
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_seen_at  timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL,
    revoked_at    timestamptz
);
CREATE INDEX sessions_staff ON sessions (staff_id) WHERE revoked_at IS NULL;

-- Invite to join this node (/join): 6-digit code.
CREATE TABLE invites (
    id             uuid PRIMARY KEY,
    email          text NOT NULL,
    name           text NOT NULL,
    role_id        uuid NOT NULL REFERENCES roles(id),
    department_id  text NOT NULL REFERENCES departments(id),
    code_hash      bytea NOT NULL,
    invited_by     uuid REFERENCES staff(id),
    expires_at     timestamptz NOT NULL,
    used_at        timestamptz,
    staff_id       uuid REFERENCES staff(id),            -- account created from it
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE preferences (
    staff_id          uuid PRIMARY KEY REFERENCES staff(id),
    locale            text NOT NULL DEFAULT 'en' CHECK (locale IN ('en','fr','ar')),
    notify_requests   boolean NOT NULL DEFAULT true,
    notify_records    boolean NOT NULL DEFAULT true,
    digest            text NOT NULL DEFAULT 'daily' CHECK (digest IN ('off','daily','weekly')),
    updated_at        timestamptz NOT NULL DEFAULT now()
    -- critical alerts are always on: no column
);

-- +goose Down
DROP TABLE preferences;
DROP TABLE invites;
DROP TABLE sessions;
DROP TABLE second_factors;
DROP TABLE credentials;
DROP TABLE staff;
DROP TABLE roles;
DROP TABLE departments;
