package identity_test

import (
	"context"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/identity"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// fakeRepo keeps identity data in memory. Methods a test does not need panic
// through the embedded nil interface.
type fakeRepo struct {
	identity.Repo
	staff    map[uuid.UUID]identity.Staff
	hashes   map[uuid.UUID]string
	sessions map[uuid.UUID]identity.Session
	invites  map[uuid.UUID]identity.Invite
	used     map[uuid.UUID]bool
	roles    map[string]identity.Role
	depts    map[string]bool
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		staff: map[uuid.UUID]identity.Staff{}, hashes: map[uuid.UUID]string{}, sessions: map[uuid.UUID]identity.Session{},
		invites: map[uuid.UUID]identity.Invite{}, used: map[uuid.UUID]bool{},
		roles: map[string]identity.Role{"Nurse": {ID: uuid.New(), Name: "Nurse"}},
		depts: map[string]bool{"oncology": true, "cardiology": true},
	}
}

func (f *fakeRepo) StaffByEmail(_ context.Context, _ domain.Tx, email string) (identity.Staff, error) {
	for _, s := range f.staff {
		if s.Email == email {
			return s, nil
		}
	}
	return identity.Staff{}, domain.ErrNotFound
}
func (f *fakeRepo) StaffByID(_ context.Context, _ domain.Tx, id uuid.UUID) (identity.Staff, error) {
	if s, ok := f.staff[id]; ok {
		return s, nil
	}
	return identity.Staff{}, domain.ErrNotFound
}
func (f *fakeRepo) StaffEmailTaken(_ context.Context, _ domain.Tx, email string, except uuid.UUID) (bool, error) {
	s, err := f.StaffByEmail(context.Background(), nil, email)
	return err == nil && s.ID != except, nil
}
func (f *fakeRepo) PasswordHash(_ context.Context, _ domain.Tx, id uuid.UUID) (string, error) {
	if h, ok := f.hashes[id]; ok {
		return h, nil
	}
	return "", domain.ErrNotFound
}
func (f *fakeRepo) SetPassword(_ context.Context, _ domain.Tx, id uuid.UUID, h string, _ time.Time) error {
	f.hashes[id] = h
	return nil
}
func (f *fakeRepo) InsertSession(_ context.Context, _ domain.Tx, s identity.Session) error {
	f.sessions[s.ID] = s
	return nil
}
func (f *fakeRepo) SessionByToken(_ context.Context, _ domain.Tx, hash []byte) (identity.Session, error) {
	for _, s := range f.sessions {
		if string(s.TokenHash) == string(hash) {
			return s, nil
		}
	}
	return identity.Session{}, domain.ErrNotFound
}
func (f *fakeRepo) ExtendSession(_ context.Context, _ domain.Tx, id uuid.UUID, seen, exp time.Time) error {
	s := f.sessions[id]
	s.LastSeenAt, s.ExpiresAt = seen, exp
	f.sessions[id] = s
	return nil
}
func (f *fakeRepo) TouchStaff(context.Context, domain.Tx, uuid.UUID, time.Time) error { return nil }
func (f *fakeRepo) Preferences(context.Context, domain.Tx, uuid.UUID) (identity.Preferences, error) {
	return identity.Preferences{}, domain.ErrNotFound
}
func (f *fakeRepo) SetPreferences(context.Context, domain.Tx, identity.Preferences, time.Time) error {
	return nil
}
func (f *fakeRepo) InsertStaff(_ context.Context, _ domain.Tx, s identity.Staff, _ time.Time) error {
	f.staff[s.ID] = s
	return nil
}
func (f *fakeRepo) DepartmentExists(_ context.Context, _ domain.Tx, id string) (bool, error) {
	return f.depts[id], nil
}
func (f *fakeRepo) LiveInviteByCode(_ context.Context, _ domain.Tx, hash []byte, now time.Time) (identity.Invite, error) {
	for _, i := range f.invites {
		if string(i.CodeHash) == string(hash) && !f.used[i.ID] && now.Before(i.ExpiresAt) {
			return i, nil
		}
	}
	return identity.Invite{}, domain.ErrNotFound
}
func (f *fakeRepo) MarkInviteUsed(_ context.Context, _ domain.Tx, id, _ uuid.UUID, _ time.Time) error {
	f.used[id] = true
	return nil
}
func (f *fakeRepo) RoleByName(_ context.Context, _ domain.Tx, name string) (identity.Role, error) {
	if r, ok := f.roles[name]; ok {
		return r, nil
	}
	return identity.Role{}, domain.ErrNotFound
}
func (f *fakeRepo) UpdateAssignment(_ context.Context, _ domain.Tx, s identity.Staff, _ time.Time) error {
	f.staff[s.ID] = s
	return nil
}

// fakeTx runs fn and keeps the audit rows only when it commits.
type fakeTx struct {
	audit   []domain.AuditEntry
	pending []domain.AuditEntry
}

func (t *fakeTx) InTx(ctx context.Context, fn func(context.Context, domain.Tx) error) error {
	t.pending = nil
	if err := fn(ctx, t); err != nil {
		return err
	}
	t.audit = append(t.audit, t.pending...)
	return nil
}

func (t *fakeTx) Record(_ context.Context, _ domain.Tx, e domain.AuditEntry) error {
	t.pending = append(t.pending, e)
	return nil
}

type fixedClock struct{ t time.Time }

func (c *fixedClock) Now() time.Time { return c.t }

type seqIDs struct{}

func (seqIDs) New() uuid.UUID { return uuid.New() }

type fixture struct {
	svc   *identity.Service
	repo  *fakeRepo
	tx    *fakeTx
	clock *fixedClock
	admin identity.Staff
	nurse identity.Staff
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	repo, tx, clock := newFakeRepo(), &fakeTx{}, &fixedClock{t: time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)}
	hash, err := identity.Scrypt{}.Hash("saga-demo-2026")
	if err != nil {
		t.Fatal(err)
	}
	admin := identity.Staff{ID: uuid.New(), Name: "Dr. Yacine Haddad", Email: "yacine.haddad@chu-alger.dz", Admin: true, Role: "Nurse", DepartmentID: "cardiology"}
	nurse := identity.Staff{ID: uuid.New(), Name: "Rania Djebbar", Email: "rania.djebbar@chu-alger.dz", Role: "Nurse", DepartmentID: "cardiology"}
	for _, s := range []identity.Staff{admin, nurse} {
		repo.staff[s.ID], repo.hashes[s.ID] = s, hash
	}
	svc := identity.NewService(tx, repo, tx, clock, seqIDs{}, identity.Config{SessionTTL: 12 * time.Hour})
	return fixture{svc: svc, repo: repo, tx: tx, clock: clock, admin: admin, nurse: nurse}
}

func as(s identity.Staff) context.Context {
	return domain.WithActor(context.Background(), domain.Actor{StaffID: s.ID, Name: s.Name, Admin: s.Admin})
}

func TestSignIn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()

	cu, token, err := f.svc.SignIn(ctx, "yacine.haddad@chu-alger.dz", "saga-demo-2026", identity.Client{})
	if err != nil || token == "" || !cu.Admin {
		t.Fatalf("sign-in: %v, token %q, admin %v", err, token, cu.Admin)
	}
	if len(f.tx.audit) != 1 || f.tx.audit[0].Action != "signed in" {
		t.Fatalf("audit = %+v, want one signed in row", f.tx.audit)
	}
	a, err := f.svc.Authenticate(ctx, token)
	if err != nil || a.StaffID != f.admin.ID {
		t.Fatalf("authenticate: %v %v", a, err)
	}

	_, _, wrong := f.svc.SignIn(ctx, "yacine.haddad@chu-alger.dz", "nope", identity.Client{})
	_, _, unknown := f.svc.SignIn(ctx, "nobody@chu-alger.dz", "saga-demo-2026", identity.Client{})
	if !errors.Is(wrong, domain.ErrUnauthenticated) || !errors.Is(unknown, domain.ErrUnauthenticated) {
		t.Fatalf("wrong password %v, unknown e-mail %v: want both unauthenticated", wrong, unknown)
	}
}

func TestSignInLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	for range 5 {
		if _, _, err := f.svc.SignIn(ctx, "rania.djebbar@chu-alger.dz", "wrong", identity.Client{}); !errors.Is(err, domain.ErrUnauthenticated) {
			t.Fatalf("attempt: %v", err)
		}
	}
	if _, _, err := f.svc.SignIn(ctx, "rania.djebbar@chu-alger.dz", "saga-demo-2026", identity.Client{}); !errors.Is(err, domain.ErrTooManyRequests) {
		t.Fatalf("6th attempt = %v, want too many requests", err)
	}
	f.clock.t = f.clock.t.Add(15 * time.Minute)
	if _, _, err := f.svc.SignIn(ctx, "rania.djebbar@chu-alger.dz", "saga-demo-2026", identity.Client{}); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

func TestAuthenticateExpiry(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	_, token, err := f.svc.SignIn(ctx, "rania.djebbar@chu-alger.dz", "saga-demo-2026", identity.Client{})
	if err != nil {
		t.Fatal(err)
	}
	f.clock.t = f.clock.t.Add(11 * time.Hour) // slides the expiry
	if _, err := f.svc.Authenticate(ctx, token); err != nil {
		t.Fatalf("within the TTL: %v", err)
	}
	f.clock.t = f.clock.t.Add(11 * time.Hour)
	if _, err := f.svc.Authenticate(ctx, token); err != nil {
		t.Fatalf("slid expiry: %v", err)
	}
	f.clock.t = f.clock.t.Add(13 * time.Hour)
	if _, err := f.svc.Authenticate(ctx, token); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("after the TTL: %v", err)
	}
}

func TestJoin(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	inv := identity.Invite{
		ID: uuid.New(), Email: "nadia.ferhat@chu-alger.dz", Name: "Nadia Ferhat", RoleID: f.repo.roles["Nurse"].ID,
		DepartmentID: "oncology", CodeHash: identity.HashCode("123456"), ExpiresAt: f.clock.t.Add(time.Hour),
	}
	f.repo.invites[inv.ID] = inv
	in := identity.JoinInput{Code: "123456", Name: "Nadia Ferhat", DepartmentID: "oncology", Password: "12345678901"}
	ctx := context.Background()

	_, _, err := f.svc.Join(ctx, in, identity.Client{IP: "10.0.0.1"})
	var v *domain.ValidationError
	if !errors.As(err, &v) || v.Fields["password"] == "" {
		t.Fatalf("11 characters: %v, want a password validation error", err)
	}
	in.Password = "123456789012"
	cu, token, err := f.svc.Join(ctx, in, identity.Client{IP: "10.0.0.1"})
	if err != nil || token == "" || cu.Email != inv.Email {
		t.Fatalf("12 characters: %v %+v", err, cu)
	}
	if len(f.tx.audit) != 1 || f.tx.audit[0].Action != "joined" {
		t.Fatalf("audit = %+v", f.tx.audit)
	}
	if _, _, err := f.svc.Join(ctx, in, identity.Client{IP: "10.0.0.1"}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("reused code: %v, want not found", err)
	}
}

func TestUpdateStaffRules(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	no := false

	_, err := f.svc.UpdateStaff(as(f.nurse), f.admin.ID, identity.StaffPatch{Admin: &no})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("non-admin: %v, want forbidden", err)
	}
	if len(f.tx.audit) != 1 || f.tx.audit[0].Action != "deny" {
		t.Fatalf("audit = %+v, want one deny row", f.tx.audit)
	}
	if _, err := f.svc.UpdateStaff(as(f.admin), f.admin.ID, identity.StaffPatch{Admin: &no}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("self-demotion: %v, want forbidden", err)
	}
	onco := "oncology"
	st, err := f.svc.UpdateStaff(as(f.admin), f.nurse.ID, identity.StaffPatch{DepartmentID: &onco})
	if err != nil || st.DepartmentID != "oncology" {
		t.Fatalf("admin update: %v %+v", err, st)
	}
}

func TestTOTP(t *testing.T) {
	t.Parallel()
	// RFC 6238 appendix B, SHA-1 secret, last 6 digits.
	secret := []byte("12345678901234567890")
	cases := map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"}
	for unix, want := range cases {
		if got := identity.TOTP(secret, time.Unix(unix, 0)); got != want {
			t.Errorf("TOTP(%d) = %s, want %s", unix, got, want)
		}
	}
	now := time.Unix(1234567890, 0)
	if !identity.CheckTOTP(secret, identity.TOTP(secret, now.Add(-30*time.Second)), now) {
		t.Error("previous step should pass")
	}
	if identity.CheckTOTP(secret, identity.TOTP(secret, now.Add(-90*time.Second)), now) {
		t.Error("a code three steps old should fail")
	}
}

func TestScrypt(t *testing.T) {
	t.Parallel()
	h, err := identity.Scrypt{}.Hash("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !(identity.Scrypt{}).Verify(h, "correct horse") || (identity.Scrypt{}).Verify(h, "wrong horse") || (identity.Scrypt{}).Verify("garbage", "x") {
		t.Fatal("verify does not match hash")
	}
	if len(hex.EncodeToString(identity.HashToken("t"))) != 64 {
		t.Fatal("token hash is not sha256")
	}
}

// factorRepo gives the admin one TOTP factor.
type factorRepo struct {
	*fakeRepo
	staffID uuid.UUID
	secret  []byte
}

func (r factorRepo) TOTPFactors(_ context.Context, _ domain.Tx, id uuid.UUID) ([]identity.SecondFactor, error) {
	if id == r.staffID {
		return []identity.SecondFactor{{ID: uuid.New(), Secret: r.secret}}, nil
	}
	return nil, nil
}

func TestDemoSecondFactorCode(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	repo := factorRepo{fakeRepo: f.repo, staffID: f.admin.ID, secret: []byte("saga-demo-totp-secret-2026")}
	cases := []struct {
		name string
		demo bool
		who  identity.Staff
		want error
	}{
		{"demo node, factor", true, f.admin, nil},
		{"demo node, no factor", true, f.nurse, domain.ErrNotFound},
		{"not a demo node", false, f.admin, domain.ErrNotFound},
	}
	for _, c := range cases {
		svc := identity.NewService(f.tx, repo, f.tx, f.clock, seqIDs{}, identity.Config{SessionTTL: time.Hour, Demo: c.demo})
		code, err := svc.DemoSecondFactorCode(as(c.who))
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
			continue
		}
		if c.want == nil && !identity.CheckTOTP(repo.secret, code, f.clock.t) {
			t.Errorf("%s: code %q does not pass the second factor", c.name, code)
		}
	}
}
