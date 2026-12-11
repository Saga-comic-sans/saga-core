-- Assistant module: the signed-in member's threads and messages, and the
-- read-only retrieval queries behind the agent's tools. Every list is bounded.
-- Query names carry the Assistant prefix so they never clash with the
-- patients and records modules.

-- name: ListAssistantThreads :many
SELECT * FROM assistant_threads WHERE staff_id = $1 ORDER BY updated_at DESC LIMIT 200;

-- name: GetAssistantThread :one
SELECT * FROM assistant_threads WHERE id = $1 AND staff_id = $2;

-- name: InsertAssistantThread :exec
INSERT INTO assistant_threads (id, staff_id, title, patient_id, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $5);

-- name: TouchAssistantThread :exec
UPDATE assistant_threads SET updated_at = $2 WHERE id = $1;

-- name: RenameAssistantThread :execrows
UPDATE assistant_threads SET title = $3, updated_at = $4 WHERE id = $1 AND staff_id = $2;

-- name: DeleteAssistantThread :execrows
DELETE FROM assistant_threads WHERE id = $1 AND staff_id = $2;

-- name: ListAssistantMessages :many
SELECT * FROM assistant_messages WHERE thread_id = $1 ORDER BY at, id LIMIT 500;

-- name: InsertAssistantMessage :exec
INSERT INTO assistant_messages (id, thread_id, role, text, sources, components, at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- ---------------------------------------------------------------- retrieval (read-only)

-- name: AssistantSearchPatients :many
-- MRN or national id exact, or first / last name prefix. query is escaped for LIKE by the caller.
SELECT sqlc.embed(p), d.name AS department_name
FROM patients p JOIN departments d ON d.id = p.department_id
WHERE p.merged_into_id IS NULL
  AND (p.mrn = sqlc.arg(exact)
       OR p.nin = sqlc.arg(exact)
       OR lower(p.last_name) LIKE sqlc.arg(prefix)::text || '%'
       OR lower(p.first_name) LIKE sqlc.arg(prefix)::text || '%')
ORDER BY p.last_name, p.first_name
LIMIT sqlc.arg(row_limit);

-- name: AssistantGetPatient :one
SELECT sqlc.embed(p), d.name AS department_name
FROM patients p JOIN departments d ON d.id = p.department_id
WHERE p.id = $1;

-- name: AssistantListVitals :many
SELECT * FROM vitals WHERE patient_id = sqlc.arg(patient_id) ORDER BY taken_at DESC LIMIT sqlc.arg(row_limit);

-- name: AssistantListMedications :many
SELECT * FROM medications WHERE patient_id = $1 AND stopped_at IS NULL ORDER BY since DESC LIMIT 100;

-- name: AssistantListPatientsByStatus :many
SELECT sqlc.embed(p), d.name AS department_name
FROM patients p JOIN departments d ON d.id = p.department_id
WHERE p.status = sqlc.arg(status) AND p.merged_into_id IS NULL
  AND (sqlc.narg(department_id)::text IS NULL OR p.department_id = sqlc.narg(department_id))
ORDER BY p.admitted_at DESC
LIMIT sqlc.arg(row_limit);

-- name: AssistantCensus :many
-- Current patients per department and status (one hospital: a few hundred rows at most).
SELECT p.department_id, d.name AS department_name, p.status, count(*)::int AS patients
FROM patients p JOIN departments d ON d.id = p.department_id
WHERE p.merged_into_id IS NULL AND p.status <> 'discharged'
GROUP BY p.department_id, d.name, p.status
ORDER BY d.name, p.status
LIMIT 500;

-- ---------------------------------------------------------------- demo seed
-- Synthetic patients for the assistant demo. Remove with seed/assistant.go
-- once the patients seeder of feat/6-patients-records lands.

-- name: AssistantSeedPatient :exec
INSERT INTO patients (id, home_peer_id, mrn, nin, first_name, last_name, sex, dob, blood_type, phone, wilaya,
                      allergies, department_id, ward, bed, status, admitted_at, reason, diagnosis_code, diagnosis_label,
                      created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $21);

-- name: AssistantSeedVital :exec
INSERT INTO vitals (id, patient_id, label, value, unit, range, state, taken_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: AssistantSeedMedication :exec
INSERT INTO medications (id, patient_id, name, dose, frequency, prescribed_by, since)
VALUES ($1, $2, $3, $4, $5, $6, $7);
