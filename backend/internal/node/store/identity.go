package store

import (
	"context"
	"time"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/identity"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

func toStaff(s sqlc.Staff, role string) identity.Staff {
	return identity.Staff{
		ID: s.ID, Name: s.Name, Title: s.Title, Email: s.Email, Phone: s.Phone, RoleID: s.RoleID, Role: role,
		DepartmentID: s.DepartmentID, Shift: s.Shift, Admin: s.NetworkAdmin, LastActiveAt: fromPgTime(s.LastActiveAt),
	}
}

// ListDepartments implements identity.Repo.
func (s *Store) ListDepartments(ctx context.Context, tx domain.Tx) ([]identity.Department, error) {
	rows, err := s.Q(tx).ListDepartments(ctx)
	out := make([]identity.Department, len(rows))
	for i, d := range rows {
		out[i] = identity.Department{ID: d.ID, Name: d.Name, Head: d.Head, Floor: d.Floor, Beds: int(d.Beds)}
	}
	return out, mapErr(err)
}

// DepartmentExists implements identity.Repo.
func (s *Store) DepartmentExists(ctx context.Context, tx domain.Tx, id string) (bool, error) {
	ok, err := s.Q(tx).DepartmentExists(ctx, id)
	return ok, mapErr(err)
}

// ListRoles implements identity.Repo.
func (s *Store) ListRoles(ctx context.Context, tx domain.Tx) ([]identity.Role, error) {
	rows, err := s.Q(tx).ListRoles(ctx)
	out := make([]identity.Role, len(rows))
	for i, r := range rows {
		out[i] = identity.Role{ID: r.ID, Name: r.Name}
	}
	return out, mapErr(err)
}

// RoleByName implements identity.Repo.
func (s *Store) RoleByName(ctx context.Context, tx domain.Tx, name string) (identity.Role, error) {
	r, err := s.Q(tx).GetRoleByName(ctx, name)
	return identity.Role{ID: r.ID, Name: r.Name}, mapErr(err)
}

// ListStaff implements identity.Repo.
func (s *Store) ListStaff(ctx context.Context, tx domain.Tx) ([]identity.Staff, error) {
	rows, err := s.Q(tx).ListStaff(ctx)
	out := make([]identity.Staff, len(rows))
	for i, r := range rows {
		out[i] = toStaff(r.Staff, r.RoleName)
	}
	return out, mapErr(err)
}

// StaffByID implements identity.Repo.
func (s *Store) StaffByID(ctx context.Context, tx domain.Tx, id uuid.UUID) (identity.Staff, error) {
	r, err := s.Q(tx).GetStaff(ctx, id)
	return toStaff(r.Staff, r.RoleName), mapErr(err)
}

// StaffByEmail implements identity.Repo.
func (s *Store) StaffByEmail(ctx context.Context, tx domain.Tx, email string) (identity.Staff, error) {
	r, err := s.Q(tx).GetStaffByEmail(ctx, email)
	return toStaff(r.Staff, r.RoleName), mapErr(err)
}

// StaffEmailTaken implements identity.Repo.
func (s *Store) StaffEmailTaken(ctx context.Context, tx domain.Tx, email string, except uuid.UUID) (bool, error) {
	ok, err := s.Q(tx).StaffEmailTaken(ctx, sqlc.StaffEmailTakenParams{Email: email, ExceptID: except})
	return ok, mapErr(err)
}

// InsertStaff implements identity.Repo.
func (s *Store) InsertStaff(ctx context.Context, tx domain.Tx, st identity.Staff, now time.Time) error {
	return mapErr(s.Q(tx).InsertStaff(ctx, sqlc.InsertStaffParams{
		ID: st.ID, Name: st.Name, Title: st.Title, Email: st.Email, Phone: st.Phone, RoleID: st.RoleID,
		DepartmentID: st.DepartmentID, Shift: st.Shift, NetworkAdmin: st.Admin, LastActiveAt: pgTime(st.LastActiveAt), CreatedAt: now,
	}))
}

// UpdateProfile implements identity.Repo.
func (s *Store) UpdateProfile(ctx context.Context, tx domain.Tx, st identity.Staff, now time.Time) error {
	return mapErr(s.Q(tx).UpdateStaffProfile(ctx, sqlc.UpdateStaffProfileParams{
		ID: st.ID, Name: st.Name, Title: st.Title, Email: st.Email, Phone: st.Phone, UpdatedAt: now,
	}))
}

// UpdateAssignment implements identity.Repo.
func (s *Store) UpdateAssignment(ctx context.Context, tx domain.Tx, st identity.Staff, now time.Time) error {
	return mapErr(s.Q(tx).UpdateStaffAssignment(ctx, sqlc.UpdateStaffAssignmentParams{
		ID: st.ID, RoleID: st.RoleID, DepartmentID: st.DepartmentID, NetworkAdmin: st.Admin, UpdatedAt: now,
	}))
}

// TouchStaff implements identity.Repo.
func (s *Store) TouchStaff(ctx context.Context, tx domain.Tx, id uuid.UUID, now time.Time) error {
	return mapErr(s.Q(tx).TouchStaff(ctx, sqlc.TouchStaffParams{ID: id, LastActiveAt: at(now)}))
}

// RemoveStaff implements identity.Repo.
func (s *Store) RemoveStaff(ctx context.Context, tx domain.Tx, id uuid.UUID, now time.Time) error {
	return mapErr(s.Q(tx).RemoveStaff(ctx, sqlc.RemoveStaffParams{ID: id, RemovedAt: at(now)}))
}

// PasswordHash implements identity.Repo.
func (s *Store) PasswordHash(ctx context.Context, tx domain.Tx, staffID uuid.UUID) (string, error) {
	c, err := s.Q(tx).GetCredentials(ctx, staffID)
	return c.PasswordHash, mapErr(err)
}

// SetPassword implements identity.Repo.
func (s *Store) SetPassword(ctx context.Context, tx domain.Tx, staffID uuid.UUID, hash string, now time.Time) error {
	return mapErr(s.Q(tx).UpsertCredentials(ctx, sqlc.UpsertCredentialsParams{StaffID: staffID, PasswordHash: hash, PasswordSetAt: now}))
}

// TOTPFactors implements identity.Repo.
func (s *Store) TOTPFactors(ctx context.Context, tx domain.Tx, staffID uuid.UUID) ([]identity.SecondFactor, error) {
	rows, err := s.Q(tx).ListSecondFactors(ctx, sqlc.ListSecondFactorsParams{StaffID: staffID, Kind: "totp"})
	out := make([]identity.SecondFactor, len(rows))
	for i, f := range rows {
		out[i] = identity.SecondFactor{ID: f.ID, Secret: f.Secret}
	}
	return out, mapErr(err)
}

// TouchSecondFactor implements identity.Repo.
func (s *Store) TouchSecondFactor(ctx context.Context, tx domain.Tx, id uuid.UUID, now time.Time) error {
	return mapErr(s.Q(tx).TouchSecondFactor(ctx, sqlc.TouchSecondFactorParams{ID: id, LastUsedAt: at(now)}))
}

// InsertSession implements identity.Repo.
func (s *Store) InsertSession(ctx context.Context, tx domain.Tx, ss identity.Session) error {
	return mapErr(s.Q(tx).InsertSession(ctx, sqlc.InsertSessionParams{
		ID: ss.ID, StaffID: ss.StaffID, TokenHash: ss.TokenHash, Device: ss.Device, CreatedAt: ss.CreatedAt, ExpiresAt: ss.ExpiresAt,
	}))
}

func toSession(r sqlc.Session) identity.Session {
	return identity.Session{
		ID: r.ID, StaffID: r.StaffID, TokenHash: r.TokenHash, Device: r.Device, SecondFactor: r.SecondFactor,
		CreatedAt: r.CreatedAt, LastSeenAt: r.LastSeenAt, ExpiresAt: r.ExpiresAt,
	}
}

// SessionByToken implements identity.Repo.
func (s *Store) SessionByToken(ctx context.Context, tx domain.Tx, tokenHash []byte) (identity.Session, error) {
	r, err := s.Q(tx).GetSessionByToken(ctx, tokenHash)
	return toSession(r), mapErr(err)
}

// ExtendSession implements identity.Repo.
func (s *Store) ExtendSession(ctx context.Context, tx domain.Tx, id uuid.UUID, lastSeen, expires time.Time) error {
	return mapErr(s.Q(tx).ExtendSession(ctx, sqlc.ExtendSessionParams{ID: id, LastSeenAt: lastSeen, ExpiresAt: expires}))
}

// MarkSecondFactor implements identity.Repo.
func (s *Store) MarkSecondFactor(ctx context.Context, tx domain.Tx, id uuid.UUID) error {
	return mapErr(s.Q(tx).MarkSessionSecondFactor(ctx, id))
}

// ListSessions implements identity.Repo.
func (s *Store) ListSessions(ctx context.Context, tx domain.Tx, staffID uuid.UUID, now time.Time) ([]identity.Session, error) {
	rows, err := s.Q(tx).ListActiveSessions(ctx, sqlc.ListActiveSessionsParams{StaffID: staffID, Now: now})
	out := make([]identity.Session, len(rows))
	for i, r := range rows {
		out[i] = toSession(r)
	}
	return out, mapErr(err)
}

// RevokeSession implements identity.Repo.
func (s *Store) RevokeSession(ctx context.Context, tx domain.Tx, id, staffID uuid.UUID, now time.Time) (bool, error) {
	n, err := s.Q(tx).RevokeSession(ctx, sqlc.RevokeSessionParams{ID: id, StaffID: staffID, RevokedAt: at(now)})
	return n > 0, mapErr(err)
}

// RevokeOtherSessions implements identity.Repo.
func (s *Store) RevokeOtherSessions(ctx context.Context, tx domain.Tx, staffID, keep uuid.UUID, now time.Time) error {
	return mapErr(s.Q(tx).RevokeOtherSessions(ctx, sqlc.RevokeOtherSessionsParams{StaffID: staffID, ID: keep, RevokedAt: at(now)}))
}

// RevokeAllSessions implements identity.Repo.
func (s *Store) RevokeAllSessions(ctx context.Context, tx domain.Tx, staffID uuid.UUID, now time.Time) error {
	return mapErr(s.Q(tx).RevokeAllSessions(ctx, sqlc.RevokeAllSessionsParams{StaffID: staffID, RevokedAt: at(now)}))
}

// InsertInvite implements identity.Repo.
func (s *Store) InsertInvite(ctx context.Context, tx domain.Tx, inv identity.Invite) error {
	return mapErr(s.Q(tx).InsertInvite(ctx, sqlc.InsertInviteParams{
		ID: inv.ID, Email: inv.Email, Name: inv.Name, RoleID: inv.RoleID, DepartmentID: inv.DepartmentID,
		CodeHash: inv.CodeHash, InvitedBy: pgUUID(inv.InvitedBy), ExpiresAt: inv.ExpiresAt, CreatedAt: inv.CreatedAt,
	}))
}

// InviteCodeLive implements identity.Repo.
func (s *Store) InviteCodeLive(ctx context.Context, tx domain.Tx, codeHash []byte, now time.Time) (bool, error) {
	ok, err := s.Q(tx).InviteCodeLive(ctx, sqlc.InviteCodeLiveParams{CodeHash: codeHash, Now: now})
	return ok, mapErr(err)
}

// InviteEmailLive implements identity.Repo.
func (s *Store) InviteEmailLive(ctx context.Context, tx domain.Tx, email string, now time.Time) (bool, error) {
	ok, err := s.Q(tx).InviteEmailLive(ctx, sqlc.InviteEmailLiveParams{Email: email, Now: now})
	return ok, mapErr(err)
}

func toInvite(i sqlc.Invite, role string) identity.Invite {
	return identity.Invite{
		ID: i.ID, Email: i.Email, Name: i.Name, RoleID: i.RoleID, Role: role, DepartmentID: i.DepartmentID,
		CodeHash: i.CodeHash, InvitedBy: fromPgUUID(i.InvitedBy), ExpiresAt: i.ExpiresAt, CreatedAt: i.CreatedAt,
	}
}

// LiveInviteByCode implements identity.Repo; it locks the invite row.
func (s *Store) LiveInviteByCode(ctx context.Context, tx domain.Tx, codeHash []byte, now time.Time) (identity.Invite, error) {
	i, err := s.Q(tx).GetLiveInviteByCode(ctx, sqlc.GetLiveInviteByCodeParams{CodeHash: codeHash, Now: now})
	return toInvite(i, ""), mapErr(err)
}

// ListLiveInvites implements identity.Repo.
func (s *Store) ListLiveInvites(ctx context.Context, tx domain.Tx, now time.Time) ([]identity.Invite, error) {
	rows, err := s.Q(tx).ListLiveInvites(ctx, now)
	out := make([]identity.Invite, len(rows))
	for i, r := range rows {
		out[i] = toInvite(r.Invite, r.RoleName)
	}
	return out, mapErr(err)
}

// MarkInviteUsed implements identity.Repo.
func (s *Store) MarkInviteUsed(ctx context.Context, tx domain.Tx, id, staffID uuid.UUID, now time.Time) error {
	return mapErr(s.Q(tx).MarkInviteUsed(ctx, sqlc.MarkInviteUsedParams{ID: id, UsedAt: at(now), StaffID: pgUUID(&staffID)}))
}

// Preferences implements identity.Repo and platform.Repo.
func (s *Store) Preferences(ctx context.Context, tx domain.Tx, staffID uuid.UUID) (identity.Preferences, error) {
	p, err := s.Q(tx).GetPreferences(ctx, staffID)
	return identity.Preferences{
		StaffID: p.StaffID, Locale: p.Locale, NotifyRequests: p.NotifyRequests, NotifyRecords: p.NotifyRecords, Digest: p.Digest,
	}, mapErr(err)
}

// SetPreferences implements identity.Repo and platform.Repo.
func (s *Store) SetPreferences(ctx context.Context, tx domain.Tx, p identity.Preferences, now time.Time) error {
	return mapErr(s.Q(tx).UpsertPreferences(ctx, sqlc.UpsertPreferencesParams{
		StaffID: p.StaffID, Locale: p.Locale, NotifyRequests: p.NotifyRequests, NotifyRecords: p.NotifyRecords, Digest: p.Digest, UpdatedAt: now,
	}))
}
