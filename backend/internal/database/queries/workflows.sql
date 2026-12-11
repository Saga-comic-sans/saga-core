-- name: ListWorkflows :many
SELECT sqlc.embed(w), (SELECT count(*) FROM workflow_runs r WHERE r.workflow_id = w.id)::int AS runs
FROM workflows w
ORDER BY w.origin_peer_id NULLS FIRST, w.updated_at DESC, w.id
LIMIT 500;

-- name: GetWorkflow :one
SELECT sqlc.embed(w), (SELECT count(*) FROM workflow_runs r WHERE r.workflow_id = w.id)::int AS runs
FROM workflows w
WHERE w.id = $1;

-- name: LockWorkflow :exec
SELECT 1 FROM workflows WHERE id = $1 FOR UPDATE;

-- name: NextWorkflowNumber :one
SELECT (coalesce(max(substring(code FROM 4)::int), 0) + 1)::int
FROM workflows
WHERE origin_peer_id IS NULL AND code ~ '^WF-[0-9]+$';

-- name: InsertWorkflow :exec
INSERT INTO workflows (id, code, title, description, danger, resource, resource_type, targets, nearest_first, max_responders,
                       roles, fields, response_minutes, escalate, escalate_to, notify_sms, banner, nodes, status,
                       published_version, defined_by, published_at, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $23);

-- name: UpdateWorkflow :execrows
UPDATE workflows SET
    title = $3, description = $4, danger = $5, resource = $6, resource_type = $7, targets = $8, nearest_first = $9,
    max_responders = $10, roles = $11, fields = $12, response_minutes = $13, escalate = $14, escalate_to = $15,
    notify_sms = $16, banner = $17, nodes = $18, status = $19, published_version = $20, published_at = $21,
    updated_at = $22, version = version + 1
WHERE id = $1 AND version = $2 AND origin_peer_id IS NULL;

-- name: UpsertReceivedWorkflow :execrows
-- A definition published by another node, stored as this node's row with
-- origin_peer_id = the sender. An older published version never overwrites a newer one.
INSERT INTO workflows (id, origin_peer_id, code, title, description, danger, resource, resource_type, targets, nearest_first,
                       max_responders, roles, fields, response_minutes, escalate, escalate_to, notify_sms, banner, nodes,
                       status, published_version, defined_by, published_at, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(origin_peer_id), sqlc.arg(code), sqlc.arg(title), sqlc.arg(description), sqlc.arg(danger),
        sqlc.arg(resource), sqlc.arg(resource_type), sqlc.narg(targets), sqlc.arg(nearest_first), sqlc.arg(max_responders),
        sqlc.arg(roles), sqlc.arg(fields), sqlc.arg(response_minutes), sqlc.arg(escalate), sqlc.arg(escalate_to),
        sqlc.arg(notify_sms), sqlc.arg(banner), sqlc.arg(nodes), sqlc.arg(status), sqlc.arg(published_version),
        sqlc.arg(defined_by), sqlc.narg(published_at), sqlc.arg(at), sqlc.arg(at))
ON CONFLICT (origin_peer_id, code) WHERE origin_peer_id IS NOT NULL DO UPDATE SET
    title = EXCLUDED.title, description = EXCLUDED.description, danger = EXCLUDED.danger, resource = EXCLUDED.resource,
    resource_type = EXCLUDED.resource_type, targets = EXCLUDED.targets, nearest_first = EXCLUDED.nearest_first,
    max_responders = EXCLUDED.max_responders, roles = EXCLUDED.roles, fields = EXCLUDED.fields,
    response_minutes = EXCLUDED.response_minutes, escalate = EXCLUDED.escalate, escalate_to = EXCLUDED.escalate_to,
    notify_sms = EXCLUDED.notify_sms, banner = EXCLUDED.banner, nodes = EXCLUDED.nodes, status = EXCLUDED.status,
    published_version = EXCLUDED.published_version, defined_by = EXCLUDED.defined_by, published_at = EXCLUDED.published_at,
    updated_at = EXCLUDED.updated_at, version = workflows.version + 1
WHERE workflows.published_version <= EXCLUDED.published_version;

-- name: ArchiveReceivedWorkflow :execrows
UPDATE workflows SET status = 'archived', updated_at = sqlc.arg(at), version = version + 1
WHERE origin_peer_id = sqlc.arg(origin_peer_id) AND code = sqlc.arg(code)
  AND published_version <= sqlc.arg(published_version) AND status <> 'archived';

-- name: ReceivedWorkflowID :one
SELECT id FROM workflows WHERE origin_peer_id = $1 AND code = $2;

-- name: TruncateWorkflows :exec
TRUNCATE run_responses, workflow_runs, workflows CASCADE;

-- name: ListRuns :many
SELECT * FROM workflow_runs ORDER BY created_at DESC, id DESC LIMIT $1;

-- name: GetRun :one
SELECT * FROM workflow_runs WHERE id = $1;

-- name: LockRun :exec
SELECT 1 FROM workflow_runs WHERE id = $1 FOR UPDATE;

-- name: ListRunResponses :many
SELECT * FROM run_responses WHERE run_id = ANY(sqlc.arg(run_ids)::uuid[]) ORDER BY answered_at, peer_id;

-- name: InsertRun :execrows
-- ON CONFLICT: a run.created delivered again after its inbox row was pruned.
INSERT INTO workflow_runs (id, workflow_id, workflow_version, from_peer_id, to_peer_ids, launched_by, title, detail, danger,
                           "values", status, due_at, max_responders, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $14)
ON CONFLICT (id) DO NOTHING;

-- name: UpdateRunStatus :execrows
UPDATE workflow_runs SET status = $3, updated_at = $4, version = version + 1 WHERE id = $1 AND version = $2;

-- name: InsertRunResponse :execrows
-- One answer per target hospital; a second one is ignored.
INSERT INTO run_responses (run_id, peer_id, decision, reason, responder, answered_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (run_id, peer_id) DO NOTHING;
