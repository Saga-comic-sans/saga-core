-- Patients module: patients, the per-department patient columns, MRNs.
-- Lists are paged or bounded by one department's size and backed by
-- patients_department, the primary keys or the patients_local_mrn key.

-- name: GetDepartment :one
SELECT * FROM departments WHERE id = $1;

-- name: GetSelfPeer :one
SELECT * FROM peers WHERE is_self;

-- name: ListColumns :many
SELECT * FROM patient_columns WHERE department_id = $1 ORDER BY position, created_at LIMIT 200;

-- name: GetColumn :one
SELECT * FROM patient_columns WHERE department_id = $1 AND key = $2;

-- name: ColumnKeyTaken :one
SELECT EXISTS (SELECT 1 FROM patient_columns WHERE department_id = $1 AND key = $2);

-- name: NextColumnPosition :one
SELECT (coalesce(max(position), -1) + 1)::int FROM patient_columns WHERE department_id = $1;

-- name: InsertColumn :exec
INSERT INTO patient_columns (department_id, key, label, type, built_in, visible, required, share_with_network, format, options, position, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: UpdateColumn :exec
UPDATE patient_columns SET label = $3, visible = $4, required = $5, share_with_network = $6, position = $7
WHERE department_id = $1 AND key = $2;

-- name: DeleteColumn :exec
DELETE FROM patient_columns WHERE department_id = $1 AND key = $2;

-- name: AddCustomKey :exec
-- Existing patients of the department get null for a new column.
UPDATE patients SET custom = custom || jsonb_build_object(sqlc.arg(key)::text, null)
WHERE department_id = sqlc.arg(department_id) AND NOT custom ? sqlc.arg(key)::text;

-- name: LockMRN :exec
-- Serialises MRN allocation: two admissions never take the same number.
SELECT pg_advisory_xact_lock(7340043);

-- name: NextMRNNumber :one
SELECT (coalesce(max(substring(mrn FROM '-([0-9]+)$')::int), 7999) + 1)::int
FROM patients
WHERE origin_peer_id IS NULL AND mrn ~ ('^' || sqlc.arg(prefix)::text || '-[0-9]+$');

-- name: InsertPatient :exec
INSERT INTO patients (id, origin_peer_id, mrn, first_name, last_name, sex, dob, blood_type, phone, wilaya, allergies,
                      department_id, ward, bed, attending_id, status, admitted_at, reason, diagnosis_code, diagnosis_label,
                      custom, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23);

-- name: GetPatient :one
SELECT * FROM patients WHERE id = $1;

-- name: GetPatientForUpdate :one
SELECT * FROM patients WHERE id = $1 FOR UPDATE;

-- name: UpdatePatient :execrows
UPDATE patients SET ward = $3, bed = $4, status = $5, blood_type = $6, attending_id = $7, allergies = $8, reason = $9,
                    custom = $10, discharged_at = $11, version = version + 1, updated_at = $12
WHERE id = $1 AND version = $2;

-- name: TouchPatient :exec
UPDATE patients SET updated_at = $2 WHERE id = $1;

-- name: ListPatients :many
-- sort_key is chosen by the caller (name, mrn, dob, ward, status, attending, updated); ties go by id.
SELECT sqlc.embed(p) FROM patients p
LEFT JOIN staff s ON s.id = p.attending_id
WHERE p.department_id = sqlc.arg(department_id)
  AND (sqlc.narg(status)::text IS NULL OR p.status = sqlc.narg(status))
  AND (sqlc.narg(ward)::text IS NULL OR p.ward = sqlc.narg(ward))
  AND (sqlc.narg(attending)::uuid IS NULL OR p.attending_id = sqlc.narg(attending))
  AND (sqlc.arg(q)::text = '' OR strpos(lower(p.first_name || ' ' || p.last_name), lower(sqlc.arg(q))) > 0
       OR strpos(lower(p.mrn), lower(sqlc.arg(q))) > 0 OR strpos(lower(coalesce(p.custom ->> 'cnas', '')), lower(sqlc.arg(q))) > 0)
ORDER BY
  CASE WHEN sqlc.arg(ascending)::bool THEN
    CASE sqlc.arg(sort_key)::text
      WHEN 'name' THEN lower(p.last_name || ' ' || p.first_name)
      WHEN 'mrn' THEN p.mrn
      WHEN 'dob' THEN to_char(p.dob, 'YYYY-MM-DD')
      WHEN 'ward' THEN p.ward || ' ' || coalesce(p.bed, '')
      WHEN 'status' THEN p.status
      WHEN 'attending' THEN coalesce(s.name, '')
      ELSE to_char(p.updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS.US')
    END
  END ASC,
  CASE WHEN NOT sqlc.arg(ascending)::bool THEN
    CASE sqlc.arg(sort_key)::text
      WHEN 'name' THEN lower(p.last_name || ' ' || p.first_name)
      WHEN 'mrn' THEN p.mrn
      WHEN 'dob' THEN to_char(p.dob, 'YYYY-MM-DD')
      WHEN 'ward' THEN p.ward || ' ' || coalesce(p.bed, '')
      WHEN 'status' THEN p.status
      WHEN 'attending' THEN coalesce(s.name, '')
      ELSE to_char(p.updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS.US')
    END
  END DESC,
  p.id
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: CountPatientsByStatus :many
-- Counts per status with every filter but the tab.
SELECT p.status, count(*)::int AS n FROM patients p
WHERE p.department_id = sqlc.arg(department_id)
  AND (sqlc.narg(ward)::text IS NULL OR p.ward = sqlc.narg(ward))
  AND (sqlc.narg(attending)::uuid IS NULL OR p.attending_id = sqlc.narg(attending))
  AND (sqlc.arg(q)::text = '' OR strpos(lower(p.first_name || ' ' || p.last_name), lower(sqlc.arg(q))) > 0
       OR strpos(lower(p.mrn), lower(sqlc.arg(q))) > 0 OR strpos(lower(coalesce(p.custom ->> 'cnas', '')), lower(sqlc.arg(q))) > 0)
GROUP BY p.status;

-- name: ListWards :many
SELECT DISTINCT ward FROM patients WHERE department_id = $1 ORDER BY ward LIMIT 200;

-- name: ListAttendings :many
SELECT DISTINCT s.id, s.name FROM patients p JOIN staff s ON s.id = p.attending_id
WHERE p.department_id = $1 ORDER BY s.name LIMIT 200;

-- name: TruncatePatients :exec
TRUNCATE notifications, access_requests, shares, files, medications, vitals, comments, record_events, record_versions,
         patient_columns, patients CASCADE;
