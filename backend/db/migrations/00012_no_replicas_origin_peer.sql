-- No replicas (docs/adr/005-no-replicas-targeted-sends.md): nodes never store
-- other nodes' records. Data received through a targeted send is stored as this
-- node's own, with origin_peer_id = the sender (NULL = created here).
-- version is a local optimistic-locking counter only, never compared across nodes.

-- +goose Up

-- peers: a local projection of membership (static PEERS now, PD later). No coordinator.
ALTER TABLE peers
    DROP COLUMN is_coordinator,
    ADD COLUMN grpc_addr       text NOT NULL DEFAULT '',
    ADD COLUMN nats_url        text NOT NULL DEFAULT '',
    ADD COLUMN removed_at      timestamptz,                  -- left PEERS; rows are never deleted
    ADD COLUMN profile_is_demo boolean NOT NULL DEFAULT false;
COMMENT ON COLUMN peers.profile_is_demo IS
    'Display profile (name, city, coordinates, capacity) of another node filled by the demo seeder. Temporary: replaced by PD (static profile) and gRPC (live capacity).';

ALTER TABLE node_settings DROP COLUMN sync_interval_sec;

-- staff guests: same meaning, new name.
ALTER TABLE staff RENAME COLUMN home_peer_id TO origin_peer_id;

-- patients
ALTER TABLE patients ADD COLUMN origin_peer_id uuid REFERENCES peers(id);
UPDATE patients SET origin_peer_id = home_peer_id
WHERE home_peer_id IS DISTINCT FROM (SELECT id FROM peers WHERE is_self);
ALTER TABLE patients
    DROP COLUMN home_peer_id,            -- drops UNIQUE (home_peer_id, mrn) with it
    DROP COLUMN hlc,
    DROP COLUMN last_synced_at,
    ALTER COLUMN version TYPE bigint;
CREATE UNIQUE INDEX patients_local_mrn ON patients (mrn) WHERE origin_peer_id IS NULL;
CREATE UNIQUE INDEX patients_origin_mrn ON patients (origin_peer_id, mrn) WHERE origin_peer_id IS NOT NULL;

-- record_versions
ALTER TABLE record_versions ADD COLUMN origin_peer_id uuid REFERENCES peers(id);
UPDATE record_versions SET origin_peer_id = home_peer_id
WHERE home_peer_id IS DISTINCT FROM (SELECT id FROM peers WHERE is_self);
ALTER TABLE record_versions
    DROP COLUMN home_peer_id,
    DROP COLUMN sync_state,
    DROP COLUMN hlc,
    DROP COLUMN last_synced_at,
    ADD COLUMN version bigint NOT NULL DEFAULT 1;

-- resources
ALTER TABLE resources ADD COLUMN origin_peer_id uuid REFERENCES peers(id);
UPDATE resources SET origin_peer_id = home_peer_id
WHERE home_peer_id IS DISTINCT FROM (SELECT id FROM peers WHERE is_self);
ALTER TABLE resources
    DROP COLUMN home_peer_id,            -- drops UNIQUE (home_peer_id, code) with it
    DROP COLUMN hlc,
    DROP COLUMN last_synced_at,
    ALTER COLUMN version TYPE bigint;
CREATE UNIQUE INDEX resources_local_code ON resources (code) WHERE origin_peer_id IS NULL;
CREATE UNIQUE INDEX resources_origin_code ON resources (origin_peer_id, code) WHERE origin_peer_id IS NOT NULL;

-- workflows: version was the published version.
ALTER TABLE workflows ADD COLUMN origin_peer_id uuid REFERENCES peers(id);
UPDATE workflows SET origin_peer_id = home_peer_id
WHERE home_peer_id IS DISTINCT FROM (SELECT id FROM peers WHERE is_self);
ALTER TABLE workflows RENAME COLUMN version TO published_version;
ALTER TABLE workflows
    DROP COLUMN home_peer_id,            -- drops UNIQUE (home_peer_id, code) with it
    DROP COLUMN hlc,
    DROP COLUMN last_synced_at,
    ADD COLUMN version bigint NOT NULL DEFAULT 1;
CREATE UNIQUE INDEX workflows_local_code ON workflows (code) WHERE origin_peer_id IS NULL;
CREATE UNIQUE INDEX workflows_origin_code ON workflows (origin_peer_id, code) WHERE origin_peer_id IS NOT NULL;

-- +goose Down

DROP INDEX workflows_origin_code;
DROP INDEX workflows_local_code;
ALTER TABLE workflows
    DROP COLUMN version,
    ADD COLUMN home_peer_id uuid REFERENCES peers(id),
    ADD COLUMN hlc bigint NOT NULL DEFAULT 0,
    ADD COLUMN last_synced_at timestamptz;
ALTER TABLE workflows RENAME COLUMN published_version TO version;
UPDATE workflows SET home_peer_id = coalesce(origin_peer_id, (SELECT id FROM peers WHERE is_self));
ALTER TABLE workflows
    ALTER COLUMN home_peer_id SET NOT NULL,
    DROP COLUMN origin_peer_id,
    ADD CONSTRAINT workflows_home_peer_id_code_key UNIQUE (home_peer_id, code);

DROP INDEX resources_origin_code;
DROP INDEX resources_local_code;
ALTER TABLE resources
    ADD COLUMN home_peer_id uuid REFERENCES peers(id),
    ADD COLUMN hlc bigint NOT NULL DEFAULT 0,
    ADD COLUMN last_synced_at timestamptz,
    ALTER COLUMN version TYPE integer;
UPDATE resources SET home_peer_id = coalesce(origin_peer_id, (SELECT id FROM peers WHERE is_self));
ALTER TABLE resources
    ALTER COLUMN home_peer_id SET NOT NULL,
    DROP COLUMN origin_peer_id,
    ADD CONSTRAINT resources_home_peer_id_code_key UNIQUE (home_peer_id, code);

ALTER TABLE record_versions
    DROP COLUMN version,
    ADD COLUMN home_peer_id uuid REFERENCES peers(id),
    ADD COLUMN sync_state text NOT NULL DEFAULT 'local' CHECK (sync_state IN ('local','replicated','pending','returned')),
    ADD COLUMN hlc bigint NOT NULL DEFAULT 0,
    ADD COLUMN last_synced_at timestamptz;
UPDATE record_versions SET home_peer_id = coalesce(origin_peer_id, (SELECT id FROM peers WHERE is_self));
ALTER TABLE record_versions
    ALTER COLUMN home_peer_id SET NOT NULL,
    DROP COLUMN origin_peer_id;

DROP INDEX patients_origin_mrn;
DROP INDEX patients_local_mrn;
ALTER TABLE patients
    ADD COLUMN home_peer_id uuid REFERENCES peers(id),
    ADD COLUMN hlc bigint NOT NULL DEFAULT 0,
    ADD COLUMN last_synced_at timestamptz,
    ALTER COLUMN version TYPE integer;
UPDATE patients SET home_peer_id = coalesce(origin_peer_id, (SELECT id FROM peers WHERE is_self));
ALTER TABLE patients
    ALTER COLUMN home_peer_id SET NOT NULL,
    DROP COLUMN origin_peer_id,
    ADD CONSTRAINT patients_home_peer_id_mrn_key UNIQUE (home_peer_id, mrn);

ALTER TABLE staff RENAME COLUMN origin_peer_id TO home_peer_id;

ALTER TABLE node_settings ADD COLUMN sync_interval_sec integer NOT NULL DEFAULT 5 CHECK (sync_interval_sec > 0);

ALTER TABLE peers
    DROP COLUMN profile_is_demo,
    DROP COLUMN removed_at,
    DROP COLUMN nats_url,
    DROP COLUMN grpc_addr,
    ADD COLUMN is_coordinator boolean NOT NULL DEFAULT false;
