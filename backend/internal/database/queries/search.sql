-- Search module: ⌘K search over patients, record versions, received patients, resources
-- and workflows, and access requests to other hospitals. Patterns arrive
-- lower-cased and escaped by the domain.

-- name: SearchPatients :many
SELECT id, first_name, last_name, mrn, nin, ward, bed, department_id
FROM patients
WHERE merged_into_id IS NULL
  AND (lower(first_name || ' ' || last_name) LIKE @pattern::text
       OR mrn ILIKE @pattern::text
       OR (custom->>'cnas') ILIKE @pattern::text)
ORDER BY (department_id = @dept::text) DESC, last_name, first_name, id
LIMIT @max_rows::int;

-- name: LiveVersions :many
SELECT DISTINCT ON (patient_id) patient_id, number, author_name
FROM record_versions
WHERE patient_id = ANY(@patient_ids::uuid[])
ORDER BY patient_id, number DESC;

-- name: SearchReplicas :many
-- Patients received from other nodes with this national id (no replicas: ADR-005).
SELECT p.id, p.origin_peer_id, p.admitted_at
FROM patients p
WHERE p.nin = @nin::text
  AND p.origin_peer_id IS NOT NULL
ORDER BY p.origin_peer_id
LIMIT 20;

-- name: SearchResources :many
SELECT id, code, name, status
FROM resources
WHERE department_id = @dept::text AND lower(name) LIKE @pattern::text
ORDER BY name, id
LIMIT @max_rows::int;

-- name: SearchWorkflows :many
SELECT id, code, title, danger
FROM workflows
WHERE status <> 'archived' AND lower(title) LIKE @pattern::text
ORDER BY title, id
LIMIT @max_rows::int;

-- name: InsertAccessRequest :exec
INSERT INTO access_requests (id, patient_ref, holder_peer_id, requested_by, reason, status, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);
