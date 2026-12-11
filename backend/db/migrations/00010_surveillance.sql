-- Outbreak surveillance (FR-PUB-001): alerts raised by this hospital's
-- detector when admissions of a syndrome rise above their recent baseline.
-- An alert holds counts only, never patient rows. home_peer_id is the single
-- writer. Alerts of other hospitals will be stored here as replicas once
-- messaging between hospitals exists (docs/outbreak-surveillance.md).

-- +goose Up
CREATE TABLE surveillance_alerts (
    id               uuid PRIMARY KEY,
    home_peer_id     uuid NOT NULL REFERENCES peers(id),    -- the hospital whose detector raised it
    syndrome         text NOT NULL CHECK (syndrome IN ('respiratory','gastrointestinal','fever_sepsis','rash','neurological')),
    status           text NOT NULL DEFAULT 'open' CHECK (status IN ('open','acknowledged','resolved','dismissed')),
    severity         text NOT NULL CHECK (severity IN ('moderate','high')),
    method           text NOT NULL,                         -- ears_c2
    observed         integer NOT NULL CHECK (observed >= 0), -- admissions in the last evaluated 24 h window
    expected         real NOT NULL,                         -- baseline mean
    score            real NOT NULL,                         -- (observed - expected) / spread
    peak_observed    integer NOT NULL,
    peak_score       real NOT NULL,
    window_end       timestamptz NOT NULL,                  -- end of the last evaluated 24 h window
    detected_at      timestamptz NOT NULL,
    evaluated_at     timestamptz NOT NULL,
    acknowledged_by  uuid REFERENCES staff(id),
    acknowledged_at  timestamptz,
    closed_at        timestamptz,                           -- resolved or dismissed
    broadcast_at     timestamptz,                           -- NULL: not sent to other hospitals yet
    version          integer NOT NULL DEFAULT 1,
    hlc              bigint NOT NULL DEFAULT 0,
    last_synced_at   timestamptz,                           -- replicas only
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);
-- At most one live alert per hospital and syndrome.
CREATE UNIQUE INDEX surveillance_alerts_live ON surveillance_alerts (home_peer_id, syndrome) WHERE status IN ('open','acknowledged');
CREATE INDEX surveillance_alerts_detected ON surveillance_alerts (detected_at DESC);
CREATE INDEX surveillance_alerts_closed ON surveillance_alerts (home_peer_id, syndrome, closed_at DESC) WHERE status = 'dismissed';

-- The detector counts this hospital's admissions per 24 h window.
CREATE INDEX patients_admitted_at ON patients (admitted_at);

-- +goose Down
DROP INDEX patients_admitted_at;
DROP TABLE surveillance_alerts;
