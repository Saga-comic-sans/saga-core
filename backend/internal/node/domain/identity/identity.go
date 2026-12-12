package identity

import (
	"context"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

type Department struct {
	ID, Name, Head, Floor string
	Beds                  int
	ClosedAt              *time.Time // set while the department is closed: it takes no new patients
	ClosedReason          string
}

type Role struct {
	ID          uuid.UUID
	Name        string
	Permissions []Permission
}

type Staff struct {
	ID           uuid.UUID
	Name         string
	Title        string
	Email        string
	Phone        string
	RoleID       uuid.UUID
	Role         string
	DepartmentID string
	Shift        string
	Admin        bool
	LastActiveAt *time.Time
	Pending      bool
}

func (s Staff) LastActiveMin(now time.Time) int {
	if s.LastActiveAt == nil {
		return 0
	}
	return int(now.Sub(*s.LastActiveAt).Minutes())
}

type CurrentUser struct {
	Staff
	Locale      string
	Permissions []Permission
}

type Preferences struct {
	StaffID        uuid.UUID
	Locale         string
	NotifyRequests bool
	NotifyRecords  bool
	Digest         string
}

func DefaultPreferences(staffID uuid.UUID) Preferences {
	return Preferences{StaffID: staffID, Locale: "en", NotifyRequests: true, NotifyRecords: true, Digest: "daily"}
}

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

type Invite struct {
	ID           uuid.UUID
	Email        string
	Name         string
	RoleID       uuid.UUID
	Role         string
	DepartmentID string
	CodeHash     []byte
	Admin        bool
	InvitedBy    *uuid.UUID
	ExpiresAt    time.Time
	CreatedAt    time.Time
}

type SecondFactor struct {
	ID     uuid.UUID
	Secret []byte
}

type Repo interface {
	ListDepartments(ctx context.Context, tx domain.Tx) ([]Department, error)
	DepartmentExists(ctx context.Context, tx domain.Tx, id string) (bool, error)
	ListRoles(ctx context.Context, tx domain.Tx) ([]Role, error)
	RoleByName(ctx context.Context, tx domain.Tx, name string) (Role, error)
	RoleByID(ctx context.Context, tx domain.Tx, id uuid.UUID) (Role, error)
	InsertRole(ctx context.Context, tx domain.Tx, r Role) error
	UpdateRole(ctx context.Context, tx domain.Tx, r Role) error
	DeleteRole(ctx context.Context, tx domain.Tx, id uuid.UUID) (bool, error)
	DepartmentByID(ctx context.Context, tx domain.Tx, id string) (Department, error)
	InsertDepartment(ctx context.Context, tx domain.Tx, d Department) error
	UpdateDepartment(ctx context.Context, tx domain.Tx, d Department) error
	DeleteDepartment(ctx context.Context, tx domain.Tx, id string) (bool, error)

	LockSetup(ctx context.Context, tx domain.Tx) error
	AnyStaff(ctx context.Context, tx domain.Tx) (bool, error)
	SetupHospital(ctx context.Context, tx domain.Tx, h Hospital, departments int, at time.Time) error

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

type Config struct {
	SessionTTL time.Duration
	Demo       bool
}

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

func NewService(txr domain.TxRunner, repo Repo, audit domain.Auditor, clock domain.Clock, ids domain.IDs, cfg Config) *Service {
	return &Service{
		txr: txr, repo: repo, audit: audit, clock: clock, ids: ids, cfg: cfg,
		limiter: NewLimiter(5, 15*time.Minute),
		hasher:  Scrypt{},
	}
}

type Client struct {
	IP        string
	UserAgent string
}
