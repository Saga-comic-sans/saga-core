-- Resources module: resources and loans.

-- name: ListDepartmentResources :many
SELECT r.*, l.to_peer_id AS loaned_to
FROM resources r
LEFT JOIN LATERAL (
    SELECT to_peer_id FROM loans WHERE resource_id = r.id AND returned_at IS NULL ORDER BY since DESC LIMIT 1
) l ON true
WHERE r.department_id = $1
ORDER BY r.type, r."group", r.code
LIMIT 1000;

-- name: GetResource :one
SELECT r.*, l.to_peer_id AS loaned_to
FROM resources r
LEFT JOIN LATERAL (
    SELECT to_peer_id FROM loans WHERE resource_id = r.id AND returned_at IS NULL ORDER BY since DESC LIMIT 1
) l ON true
WHERE r.id = $1;

-- name: LockResource :exec
SELECT 1 FROM resources WHERE id = $1 FOR UPDATE;

-- name: ResourceKPIs :one
-- Beds, shared and on-loan of one department; ventilators of the node; O− of
-- the department, else the first O− of the node.
SELECT
    (SELECT count(*) FROM resources WHERE department_id = @dept::text AND type = 'bed' AND status = 'available')::int AS beds_free,
    (SELECT count(*) FROM resources WHERE department_id = @dept::text AND type = 'bed')::int AS beds_total,
    (SELECT count(*) FROM resources WHERE name LIKE 'Ventilator%' AND status = 'available')::int AS ventilators_free,
    (SELECT count(*) FROM resources WHERE name LIKE 'Ventilator%')::int AS ventilators_total,
    (SELECT count(*) FROM resources WHERE department_id = @dept::text AND shared)::int AS shared,
    (SELECT count(*) FROM loans l JOIN resources r ON r.id = l.resource_id
      WHERE r.department_id = @dept::text AND l.returned_at IS NULL)::int AS on_loan,
    coalesce((SELECT quantity FROM resources WHERE type = 'blood' AND name LIKE 'O−%'
      ORDER BY (department_id = @dept::text) DESC, code LIMIT 1), 0)::int AS o_neg,
    coalesce((SELECT threshold FROM resources WHERE type = 'blood' AND name LIKE 'O−%'
      ORDER BY (department_id = @dept::text) DESC, code LIMIT 1), 10)::int AS o_neg_threshold;

-- name: ResourceCodeTaken :one
SELECT EXISTS (SELECT 1 FROM resources WHERE home_peer_id = $1 AND code = $2);

-- name: SelfPeerID :one
SELECT id FROM peers WHERE is_self;

-- name: InsertResource :exec
INSERT INTO resources (id, home_peer_id, department_id, code, name, sub, type, "group", location, status, quantity,
                       threshold, shared, version, hlc, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, 1, $14, $15, $15);

-- name: UpdateResource :execrows
-- Writes the mutable fields when the stored version is still @version.
UPDATE resources
SET sub = @sub, location = @location, status = @status, quantity = @quantity, shared = @shared,
    version = version + 1, hlc = @hlc, updated_at = @updated_at
WHERE id = @id AND version = @version;

-- name: RecountSelfCapacity :exec
-- This node's published capacity, derived from its shared resources.
UPDATE peers SET
    shared_resources = (SELECT count(*) FROM resources WHERE home_peer_id = peers.id AND shared),
    beds_free = (SELECT count(*) FROM resources WHERE home_peer_id = peers.id AND shared AND type = 'bed' AND status = 'available'),
    beds_total = (SELECT count(*) FROM resources WHERE home_peer_id = peers.id AND shared AND type = 'bed'),
    o_neg_units = (SELECT coalesce(sum(quantity), 0) FROM resources WHERE home_peer_id = peers.id AND shared AND type = 'blood' AND name LIKE 'O−%'),
    ventilators = (SELECT count(*) FROM resources WHERE home_peer_id = peers.id AND shared AND name LIKE 'Ventilator%' AND status = 'available'),
    updated_at = @updated_at
WHERE is_self;

-- name: InsertLoan :exec
INSERT INTO loans (id, resource_id, to_peer_id, quantity, run_id, since, due_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetLoanForUpdate :one
SELECT * FROM loans WHERE id = $1 FOR UPDATE;

-- name: CloseLoan :exec
UPDATE loans SET returned_at = $2 WHERE id = $1;

-- name: InsertOutbox :exec
INSERT INTO outbox (event_id, aggregate, aggregate_id, version, hlc, type, schema_version, data, to_peer_ids, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: TruncateResources :exec
TRUNCATE loans, resources CASCADE;
