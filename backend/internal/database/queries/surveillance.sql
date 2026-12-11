-- Surveillance module: outbreak alerts and the admission counts the detector reads.
-- Counts are bounded by a time range on patients_admitted_at; alert lists by a limit.

-- name: LockSurveillanceScan :exec
-- Serialises scans: the ticker and a manual scan never evaluate at the same time.
SELECT pg_advisory_xact_lock(7340044);

-- name: CountAdmissionsByWindow :many
-- Admissions of this hospital's own patients per 24 h window ending at `until`
-- (window 0 = the last 24 h), by diagnosis code. Replicas are not counted.
SELECT floor(extract(epoch FROM (sqlc.arg(until)::timestamptz - admitted_at)) / 86400)::int AS window_index,
       diagnosis_code,
       count(*)::int AS admissions
FROM patients
WHERE home_peer_id = sqlc.arg(home_peer_id)
  AND admitted_at > sqlc.arg(since)::timestamptz
  AND admitted_at <= sqlc.arg(until)::timestamptz
GROUP BY 1, 2;

-- name: ListLiveAlertsOf :many
SELECT * FROM surveillance_alerts
WHERE home_peer_id = $1 AND status IN ('open', 'acknowledged')
LIMIT 20;

-- name: RecentlyDismissed :one
-- A dismissed alert silences its syndrome for a while, so the next scan does not reopen it.
SELECT EXISTS (
    SELECT 1 FROM surveillance_alerts
    WHERE home_peer_id = $1 AND syndrome = $2 AND status = 'dismissed' AND closed_at > sqlc.arg(since)::timestamptz
);

-- name: InsertSurveillanceAlert :exec
INSERT INTO surveillance_alerts (id, home_peer_id, syndrome, status, severity, method, observed, expected, score,
                                 peak_observed, peak_score, window_end, detected_at, evaluated_at, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16);

-- name: UpdateSurveillanceAlert :execrows
UPDATE surveillance_alerts
SET status = $3, severity = $4, observed = $5, expected = $6, score = $7, peak_observed = $8, peak_score = $9,
    window_end = $10, evaluated_at = $11, acknowledged_by = $12, acknowledged_at = $13, closed_at = $14,
    version = version + 1, updated_at = $15
WHERE id = $1 AND version = $2;

-- name: GetSurveillanceAlert :one
SELECT sqlc.embed(a), p.node_id, p.name AS hospital_name, p.is_self
FROM surveillance_alerts a JOIN peers p ON p.id = a.home_peer_id
WHERE a.id = $1;

-- name: ListSurveillanceAlerts :many
-- Live alerts first, then the most recent; this hospital's and the replicas.
SELECT sqlc.embed(a), p.node_id, p.name AS hospital_name, p.is_self
FROM surveillance_alerts a JOIN peers p ON p.id = a.home_peer_id
WHERE (NOT sqlc.arg(live_only)::bool OR a.status IN ('open', 'acknowledged'))
ORDER BY (a.status IN ('open', 'acknowledged')) DESC, a.detected_at DESC
LIMIT sqlc.arg(max_rows);
