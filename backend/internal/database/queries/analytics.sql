-- Analytics module: department widgets, all read-only and bounded by the
-- department and a date range. "Self" is this node's peer row.

-- name: AnalyticsMonthly :many
SELECT EXTRACT(YEAR FROM admitted_at)::int AS yr, EXTRACT(MONTH FROM admitted_at)::int AS mon, count(*)::int AS n
FROM patients
WHERE department_id = @dept::text AND merged_into_id IS NULL
  AND home_peer_id = (SELECT id FROM peers WHERE is_self)
  AND admitted_at >= @from_at::timestamptz AND admitted_at < @to_at::timestamptz
GROUP BY 1, 2;

-- name: AnalyticsWindow :one
SELECT count(*)::int AS admissions,
       coalesce(avg(extract(epoch FROM (coalesce(discharged_at, @now::timestamptz) - admitted_at)) / 86400), 0)::float8 AS avg_stay_days
FROM patients
WHERE department_id = @dept::text AND merged_into_id IS NULL
  AND home_peer_id = (SELECT id FROM peers WHERE is_self)
  AND admitted_at >= @from_at::timestamptz AND admitted_at < @to_at::timestamptz;

-- name: AnalyticsStay :many
SELECT bin, count(*)::int AS n FROM (
  SELECT CASE WHEN d <= 7 THEN d::text WHEN d <= 10 THEN '8–10' WHEN d <= 14 THEN '11–14' ELSE '15+' END AS bin
  FROM (
    SELECT greatest(1, ceil(extract(epoch FROM (coalesce(discharged_at, @now::timestamptz) - admitted_at)) / 86400))::int AS d
    FROM patients
    WHERE department_id = @dept::text AND merged_into_id IS NULL
      AND home_peer_id = (SELECT id FROM peers WHERE is_self)
      AND admitted_at >= @from_at::timestamptz AND admitted_at < @to_at::timestamptz
  ) s
) b
GROUP BY bin;

-- name: AnalyticsDiagnoses :many
SELECT diagnosis_code AS code, min(diagnosis_label)::text AS label, count(*)::int AS n
FROM patients
WHERE department_id = @dept::text AND merged_into_id IS NULL AND diagnosis_code <> ''
  AND home_peer_id = (SELECT id FROM peers WHERE is_self)
  AND admitted_at >= @from_at::timestamptz AND admitted_at < @to_at::timestamptz
GROUP BY diagnosis_code
ORDER BY n DESC, code
LIMIT 5;

-- name: AnalyticsFlow :many
SELECT status, count(*)::int AS n
FROM patients
WHERE department_id = @dept::text AND merged_into_id IS NULL
  AND home_peer_id = (SELECT id FROM peers WHERE is_self)
  AND status <> 'transfer'
  AND (status <> 'discharged' OR discharged_at >= @day_start::timestamptz)
GROUP BY status;

-- name: AnalyticsWards :many
-- Bed groups read "Beds · Cardio B"; the ward is the part after the prefix.
SELECT regexp_replace("group", '^Beds · ', '')::text AS ward,
       (count(*) FILTER (WHERE status = 'in-use'))::int AS used, count(*)::int AS total
FROM resources
WHERE department_id = @dept::text AND type = 'bed'
  AND home_peer_id = (SELECT id FROM peers WHERE is_self)
GROUP BY 1
ORDER BY 1;

-- name: AnalyticsRequests :one
SELECT (count(*) FILTER (WHERE from_peer_id = self.id))::int AS sent,
       (count(*) FILTER (WHERE self.id = ANY(to_peer_ids)))::int AS incoming
FROM workflow_runs, (SELECT id FROM peers WHERE is_self) self
WHERE created_at >= @from_at::timestamptz AND created_at < @to_at::timestamptz;

-- name: AnalyticsFunnel :one
SELECT count(*)::int AS received,
       (count(*) FILTER (WHERE rr.decision IN ('accepted', 'fulfilled')))::int AS accepted,
       (count(*) FILTER (WHERE rr.decision = 'fulfilled'))::int AS fulfilled,
       (count(*) FILTER (WHERE rr.decision = 'fulfilled' AND rr.answered_at <= r.due_at))::int AS within_sla
FROM workflow_runs r
LEFT JOIN run_responses rr ON rr.run_id = r.id AND rr.peer_id = (SELECT id FROM peers WHERE is_self)
WHERE (SELECT id FROM peers WHERE is_self) = ANY(r.to_peer_ids)
  AND r.created_at >= @from_at::timestamptz AND r.created_at < @to_at::timestamptz;

-- name: AnalyticsByHospital :many
SELECT p.id AS hospital_id,
       (count(*) FILTER (WHERE r.from_peer_id = self.id))::int AS sent,
       (count(*) FILTER (WHERE r.from_peer_id = p.id))::int AS received
FROM peers p
CROSS JOIN (SELECT id FROM peers WHERE is_self) self
JOIN workflow_runs r ON (r.from_peer_id = self.id AND p.id = ANY(r.to_peer_ids))
                     OR (r.from_peer_id = p.id AND self.id = ANY(r.to_peer_ids))
WHERE NOT p.is_self AND r.created_at >= @from_at::timestamptz AND r.created_at < @to_at::timestamptz
GROUP BY p.id, p.name
ORDER BY p.name;
