// Package identity is the identity module: departments, roles, staff,
// credentials, second factors, sessions, invites and preferences.
package identity

import (
	"context"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Department of this hospital; its id is a slug (cardiology).
type Department struct {
	ID, Name, Head, Floor string
	Beds                  int
}

// Role is a configurable staff role (D-23).
type Role struct {
	ID   uuid.UUID
	Name string
}

// Staff is a member of this node. Pending staff are live invites.
type Staff struct {
	ID           uuid.UUID
	Name         string
	Title        string
	Email        string
	Phone        string
	RoleID       uuid.UUID
	Role         string // role name
	DepartmentID string
	Shift        string // on-shift, on-call, off
	Admin        bool
	LastActiveAt *time.Time
	Pending      bool
}

// LastActiveMin is the number of minutes since the member was last active.
func (s Staff) LastActiveMin(now time.Time) int {
	if s.LastActiveAt == nil {
		return 0
	}
	return int(now.Sub(*s.LastActiveAt).Minutes())
}

// CurrentUser is the signed-in member with their locale.
type CurrentUser struct {
	Staff
	Locale string
}

// Preferences of one member. Critical alerts are always on.
type Preferences struct {
	StaffID        uuid.UUID
	Locale         string // en, fr, ar
	NotifyRequests bool
	NotifyRecords  bool
	Digest         string // off, daily, weekly
}

// DefaultPreferences are given to a new member.
func DefaultPreferences(staffID uuid.UUID) Preferences {
	return Preferences{StaffID: staffID, Locale: "en", NotifyRequests: true, NotifyRecords: true, Digest: "daily"}
}

// Session is one signed-in device.
type Session struct {
	ID           uuid.UUID
	StaffID      uuid.UUID
	TokenHash    []byte
	Device       string
	SecondFactor bool
	CreatedAt    time.Time
	LastSeenAt   time.Time
	ExpiresAt    time.Time
}

// Invite lets someone join this node with a 6-digit code.
type Invite struct {
	ID           uuid.UUID
	Email        string
	Name         string
	RoleID       uuid.UUID
	Role         string
	DepartmentID string
	CodeHash     []byte
	InvitedBy    *uuid.UUID
	ExpiresAt    time.Time
	CreatedAt    time.Time
}

// SecondFactor is a TOTP seed or WebAuthn credential of a member.
type SecondFactor struct {
	ID     uuid.UUID
	Secret []byte
}

// Repo is what the identity module needs from storage. tx may be nil for a
// read outside a transaction. Missing rows are domain.ErrNotFound.
type Repo interface {
	ListDepartments(ctx context.Context, tx domain.Tx) ([]Department, error)
	DepartmentExists(ctx context.Context, tx domain.Tx, id string) (bool, error)
	ListRoles(ctx context.Context, tx domain.Tx) ([]Role, error)
	RoleByName(ctx context.Context, tx domain.Tx, name string) (Role, error)

	ListStaff(ctx context.Context, tx domain.Tx) ([]Staff, error)
	StaffByID(ctx context.Context, tx domain.Tx, id uuid.UUID) (Staff, error)
	StaffByEmail(ctx context.Context, tx domain.Tx, email string) (Staff, error)
	StaffEmailTaken(ctx context.Context, tx domain.Tx, email string, except uuid.UUID) (bool, error)
	InsertStaff(ctx context.Context, tx domain.Tx, s Staff, at time.Time) error
	UpdateProfile(ctx context.Context, tx domain.Tx, s Staff, at time.Time) error
	UpdateAssignment(ctx context.Context, tx domain.Tx, s Staff, at time.Time) error
	TouchStaff(ctx context.Context, tx domain.Tx, id uuid.UUID, at time.Time) error
	RemoveStaff(ctx context.Context, tx domain.Tx, id uuid.UUID, at time.Time) error

	PasswordHash(ctx context.Context, tx domain.Tx, staffID uuid.UUID) (string, error)
	SetPassword(ctx context.Context, tx domain.Tx, staffID uuid.UUID, hash string, at time.Time) error
	TOTPFactors(ctx context.Context, tx domain.Tx, staffID uuid.UUID) ([]SecondFactor, error)
	TouchSecondFactor(ctx context.Context, tx domain.Tx, id uuid.UUID, at time.Time) error

	InsertSession(ctx context.Context, tx domain.Tx, s Session) error
	SessionByToken(ctx context.Context, tx domain.Tx, tokenHash []byte) (Session, error)
	ExtendSession(ctx context.Context, tx domain.Tx, id uuid.UUID, lastSeen, expires time.Time) error
	MarkSecondFactor(ctx context.Context, tx domain.Tx, id uuid.UUID) error
	ListSessions(ctx context.Context, tx domain.Tx, staffID uuid.UUID, now time.Time) ([]Session, error)
	RevokeSession(ctx context.Context, tx domain.Tx, id, staffID uuid.UUID, at time.Time) (bool, error)
	RevokeOtherSessions(ctx context.Context, tx domain.Tx, staffID, keep uuid.UUID, at time.Time) error
	RevokeAllSessions(ctx context.Context, tx domain.Tx, staffID uuid.UUID, at time.Time) error

	InsertInvite(ctx context.Context, tx domain.Tx, inv Invite) error
	InviteCodeLive(ctx context.Context, tx domain.Tx, codeHash []byte, now time.Time) (bool, error)
	InviteEmailLive(ctx context.Context, tx domain.Tx, email string, now time.Time) (bool, error)
	LiveInviteByCode(ctx context.Context, tx domain.Tx, codeHash []byte, now time.Time) (Invite, error)
	ListLiveInvites(ctx context.Context, tx domain.Tx, now time.Time) ([]Invite, error)
	MarkInviteUsed(ctx context.Context, tx domain.Tx, id, staffID uuid.UUID, at time.Time) error

	Preferences(ctx context.Context, tx domain.Tx, staffID uuid.UUID) (Preferences, error)
	SetPreferences(ctx context.Context, tx domain.Tx, p Preferences, at time.Time) error
}

// Config tunes the module.
type Config struct {
	SessionTTL time.Duration // sliding expiry
	Demo       bool          // SAGA_DEMO=1: invite codes are returned in the response
}

// Service runs the identity use cases.
type Service struct {
	txr     domain.TxRunner
	repo    Repo
	audit   domain.Auditor
	clock   domain.Clock
	ids     domain.IDs
	cfg     Config
	limiter *Limiter
	hasher  Hasher
}

// NewService wires the identity module.
func NewService(txr domain.TxRunner, repo Repo, audit domain.Auditor, clock domain.Clock, ids domain.IDs, cfg Config) *Service {
	return &Service{
		txr: txr, repo: repo, audit: audit, clock: clock, ids: ids, cfg: cfg,
		limiter: NewLimiter(5, 15*time.Minute),
		hasher:  Scrypt{},
	}
}

// Client describes where a request comes from.
type Client struct {
	IP        string
	UserAgent string
}
