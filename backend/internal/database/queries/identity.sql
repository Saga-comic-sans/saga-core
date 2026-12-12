-- name: ListDepartments :many
SELECT * FROM departments ORDER BY name LIMIT 1000;

-- name: DepartmentExists :one
SELECT EXISTS (SELECT 1 FROM departments WHERE id = $1);

-- name: ListRoles :many
SELECT * FROM roles ORDER BY name LIMIT 1000;

-- name: GetRoleByName :one
SELECT * FROM roles WHERE name = $1;

-- name: ListStaff :many
SELECT sqlc.embed(s), r.name AS role_name
FROM staff s JOIN roles r ON r.id = s.role_id
WHERE s.removed_at IS NULL
ORDER BY s.name
LIMIT 1000;

-- name: GetStaff :one
SELECT sqlc.embed(s), r.name AS role_name
FROM staff s JOIN roles r ON r.id = s.role_id
WHERE s.id = $1 AND s.removed_at IS NULL;

-- name: GetStaffByEmail :one
SELECT sqlc.embed(s), r.name AS role_name
FROM staff s JOIN roles r ON r.id = s.role_id
WHERE lower(s.email) = lower(sqlc.arg(email)) AND s.removed_at IS NULL;

-- name: StaffEmailTaken :one
SELECT EXISTS (
    SELECT 1 FROM staff WHERE lower(email) = lower(sqlc.arg(email)) AND removed_at IS NULL AND id <> sqlc.arg(except_id)
);

-- name: InsertStaff :exec
INSERT INTO staff (id, name, title, email, phone, role_id, department_id, shift, network_admin, last_active_at, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11);

-- name: UpdateStaffProfile :exec
UPDATE staff SET name = $2, title = $3, email = $4, phone = $5, updated_at = $6 WHERE id = $1;

-- name: UpdateStaffAssignment :exec
UPDATE staff SET role_id = $2, department_id = $3, network_admin = $4, updated_at = $5 WHERE id = $1;

-- name: TouchStaff :exec
UPDATE staff SET last_active_at = $2 WHERE id = $1;

-- name: RemoveStaff :exec
UPDATE staff SET removed_at = $2, updated_at = $2 WHERE id = $1;

-- name: GetCredentials :one
SELECT * FROM credentials WHERE staff_id = $1;

-- name: UpsertCredentials :exec
INSERT INTO credentials (staff_id, password_hash, password_set_at) VALUES ($1, $2, $3)
ON CONFLICT (staff_id) DO UPDATE SET password_hash = EXCLUDED.password_hash, password_set_at = EXCLUDED.password_set_at;

-- name: ListSecondFactors :many
SELECT * FROM second_factors WHERE staff_id = $1 AND kind = $2 ORDER BY created_at LIMIT 20;

-- name: TouchSecondFactor :exec
UPDATE second_factors SET last_used_at = $2 WHERE id = $1;

-- name: InsertSecondFactor :exec
INSERT INTO second_factors (id, staff_id, kind, label, secret, created_at) VALUES ($1, $2, $3, $4, $5, $6);

-- name: InsertSession :exec
INSERT INTO sessions (id, staff_id, token_hash, device, second_factor, created_at, last_seen_at, expires_at)
VALUES ($1, $2, $3, $4, false, $5, $5, $6);

-- name: GetSessionByToken :one
SELECT * FROM sessions WHERE token_hash = $1 AND revoked_at IS NULL;

-- name: ExtendSession :exec
UPDATE sessions SET last_seen_at = $2, expires_at = $3 WHERE id = $1;

-- name: MarkSessionSecondFactor :exec
UPDATE sessions SET second_factor = true WHERE id = $1;

-- name: ListActiveSessions :many
SELECT * FROM sessions
WHERE staff_id = $1 AND revoked_at IS NULL AND expires_at > sqlc.arg(now)
ORDER BY last_seen_at DESC
LIMIT 100;

-- name: RevokeSession :execrows
UPDATE sessions SET revoked_at = $3 WHERE id = $1 AND staff_id = $2 AND revoked_at IS NULL;

-- name: RevokeOtherSessions :exec
UPDATE sessions SET revoked_at = $3 WHERE staff_id = $1 AND id <> $2 AND revoked_at IS NULL;

-- name: RevokeAllSessions :exec
UPDATE sessions SET revoked_at = $2 WHERE staff_id = $1 AND revoked_at IS NULL;

-- name: InsertInvite :exec
INSERT INTO invites (id, email, name, role_id, department_id, code_hash, invited_by, expires_at, created_at, admin)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: InviteCodeLive :one
SELECT EXISTS (SELECT 1 FROM invites WHERE code_hash = $1 AND used_at IS NULL AND expires_at > sqlc.arg(now));

-- name: InviteEmailLive :one
SELECT EXISTS (
    SELECT 1 FROM invites WHERE lower(email) = lower(sqlc.arg(email)) AND used_at IS NULL AND expires_at > sqlc.arg(now)
);

-- name: GetLiveInviteByCode :one
SELECT * FROM invites WHERE code_hash = $1 AND used_at IS NULL AND expires_at > sqlc.arg(now)
FOR UPDATE;

-- name: MarkInviteUsed :exec
UPDATE invites SET used_at = $2, staff_id = $3 WHERE id = $1;

-- name: ListLiveInvites :many
SELECT sqlc.embed(i), r.name AS role_name
FROM invites i JOIN roles r ON r.id = i.role_id
WHERE i.used_at IS NULL AND i.expires_at > sqlc.arg(now)
ORDER BY i.created_at
LIMIT 1000;

-- name: GetPreferences :one
SELECT * FROM preferences WHERE staff_id = $1;

-- name: UpsertPreferences :exec
INSERT INTO preferences (staff_id, locale, notify_requests, notify_records, digest, updated_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (staff_id) DO UPDATE SET
    locale = EXCLUDED.locale, notify_requests = EXCLUDED.notify_requests,
    notify_records = EXCLUDED.notify_records, digest = EXCLUDED.digest, updated_at = EXCLUDED.updated_at;

-- name: InsertDepartment :exec
INSERT INTO departments (id, name, head, beds, floor) VALUES ($1, $2, $3, $4, $5);

-- name: InsertRole :exec
INSERT INTO roles (id, name, permissions) VALUES ($1, $2, $3);

-- name: GetRole :one
SELECT * FROM roles WHERE id = $1;

-- name: UpdateRole :exec
UPDATE roles SET name = $2, permissions = $3 WHERE id = $1;

-- name: DeleteRole :execrows
DELETE FROM roles WHERE id = $1;

-- name: UpdateDepartment :exec
UPDATE departments SET name = $2, head = $3, beds = $4, floor = $5, closed_at = $6, closed_reason = $7 WHERE id = $1;

-- name: DeleteDepartment :execrows
DELETE FROM departments WHERE id = $1;

-- name: LockSetup :exec
SELECT pg_advisory_xact_lock(7340051); -- own key: the outbox relay holds 7340043 for its lifetime


-- name: AnyStaff :one
SELECT EXISTS (SELECT 1 FROM staff);

-- name: SetupHospital :exec
INSERT INTO node_settings (id, hospital_name, node_id, updated_at)
SELECT true, sqlc.arg(name), p.node_id, sqlc.arg(at) FROM peers p WHERE p.is_self
ON CONFLICT (id) DO UPDATE SET hospital_name = EXCLUDED.hospital_name, updated_at = EXCLUDED.updated_at;

-- name: SetupSelfPeer :execrows
UPDATE peers SET name = sqlc.arg(name), kind = sqlc.arg(kind), city = sqlc.arg(city), wilaya = sqlc.arg(wilaya),
                 departments = sqlc.arg(departments), updated_at = sqlc.arg(at)
WHERE is_self;

-- name: TruncateIdentity :exec
TRUNCATE preferences, invites, sessions, second_factors, credentials, staff, roles, departments CASCADE;

-- name: SyncSelfDepartments :exec
-- The hospital card counts the departments that take patients: closed ones are left out.
UPDATE peers SET departments = (SELECT count(*) FROM departments WHERE closed_at IS NULL) WHERE is_self;
