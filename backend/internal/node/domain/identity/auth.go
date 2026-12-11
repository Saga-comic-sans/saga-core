package identity

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// touchEvery throttles the sliding-expiry write to one per minute per session.
const touchEvery = time.Minute

// SignIn checks the e-mail and password and opens a session. Unknown e-mail and
// wrong password give the same ErrUnauthenticated; after 5 failures for one
// e-mail in 15 minutes it gives ErrTooManyRequests.
func (s *Service) SignIn(ctx context.Context, email, password string, c Client) (CurrentUser, string, error) {
	email = strings.TrimSpace(email)
	if email == "" || password == "" {
		return CurrentUser{}, "", &domain.ValidationError{Fields: required(map[string]string{"email": email, "password": password})}
	}
	now := s.clock.Now()
	key := "sign-in:" + strings.ToLower(email)
	if s.limiter.Blocked(key, now) {
		return CurrentUser{}, "", domain.ErrTooManyRequests
	}

	st, err := s.repo.StaffByEmail(ctx, nil, email)
	hash := dummyHash()
	switch {
	case err == nil:
		if hash, err = s.repo.PasswordHash(ctx, nil, st.ID); errors.Is(err, domain.ErrNotFound) {
			hash = dummyHash() // invited account without a password yet
		} else if err != nil {
			return CurrentUser{}, "", err
		}
	case !errors.Is(err, domain.ErrNotFound):
		return CurrentUser{}, "", err
	}
	if !s.hasher.Verify(hash, password) || st.ID == uuid.Nil {
		s.limiter.Fail(key, now)
		return CurrentUser{}, "", domain.ErrUnauthenticated
	}
	s.limiter.Reset(key)

	var token string
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if token, err = s.openSession(ctx, tx, st.ID, c, now); err != nil {
			return err
		}
		if err := s.repo.TouchStaff(ctx, tx, st.ID, now); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, actorOf(st).Entry(now, "signed in", st.Name))
	})
	if err != nil {
		return CurrentUser{}, "", err
	}
	cu, err := s.currentUser(ctx, st)
	return cu, token, err
}

// Authenticate resolves a session token to its actor and slides its expiry.
func (s *Service) Authenticate(ctx context.Context, token string) (domain.Actor, error) {
	if token == "" {
		return domain.Actor{}, domain.ErrUnauthenticated
	}
	sess, err := s.repo.SessionByToken(ctx, nil, HashToken(token))
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Actor{}, domain.ErrUnauthenticated
	} else if err != nil {
		return domain.Actor{}, err
	}
	now := s.clock.Now()
	if !now.Before(sess.ExpiresAt) {
		return domain.Actor{}, domain.ErrUnauthenticated
	}
	st, err := s.repo.StaffByID(ctx, nil, sess.StaffID)
	if errors.Is(err, domain.ErrNotFound) { // removed staff
		return domain.Actor{}, domain.ErrUnauthenticated
	} else if err != nil {
		return domain.Actor{}, err
	}
	if now.Sub(sess.LastSeenAt) >= touchEvery {
		err := s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
			if err := s.repo.ExtendSession(ctx, tx, sess.ID, now, now.Add(s.cfg.SessionTTL)); err != nil {
				return err
			}
			return s.repo.TouchStaff(ctx, tx, st.ID, now)
		})
		if err != nil {
			return domain.Actor{}, err
		}
	}
	a := actorOf(st)
	a.SessionID, a.SecondFactor = sess.ID, sess.SecondFactor
	return a, nil
}

// SignOut revokes the current session.
func (s *Service) SignOut(ctx context.Context) error {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	return s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if _, err := s.repo.RevokeSession(ctx, tx, a.SessionID, a.StaffID, now); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "signed out", a.Name))
	})
}

var sixDigits = regexp.MustCompile(`^\d{6}$`)

// VerifySecondFactor checks a TOTP code and marks the session as having passed
// the second factor. A member without a TOTP factor gets ErrForbidden.
func (s *Service) VerifySecondFactor(ctx context.Context, code string) error {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return err
	}
	if !sixDigits.MatchString(code) {
		return domain.Invalid("code", "Enter the 6-digit code from your authenticator app")
	}
	now := s.clock.Now()
	key := "second-factor:" + a.StaffID.String()
	if s.limiter.Blocked(key, now) {
		return domain.ErrTooManyRequests
	}
	factors, err := s.repo.TOTPFactors(ctx, nil, a.StaffID)
	if err != nil {
		return err
	}
	if len(factors) == 0 {
		return domain.ErrForbidden
	}
	for _, f := range factors {
		if !CheckTOTP(f.Secret, code, now) {
			continue
		}
		s.limiter.Reset(key)
		return s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
			if err := s.repo.MarkSecondFactor(ctx, tx, a.SessionID); err != nil {
				return err
			}
			if err := s.repo.TouchSecondFactor(ctx, tx, f.ID, now); err != nil {
				return err
			}
			return s.audit.Record(ctx, tx, a.Entry(now, "passed second factor", a.Name))
		})
	}
	s.limiter.Fail(key, now)
	return domain.Invalid("code", "This code is not valid")
}

// JoinInput is the /join form.
type JoinInput struct {
	Code, Name, DepartmentID, Password string
}

// Join creates the account of a live invite, signs it in and uses up the code,
// all in one transaction.
func (s *Service) Join(ctx context.Context, in JoinInput, c Client) (CurrentUser, string, error) {
	in.Name = strings.TrimSpace(in.Name)
	fields := required(map[string]string{"code": in.Code, "name": in.Name, "departmentId": in.DepartmentID, "password": in.Password})
	if _, ok := fields["code"]; !ok && !sixDigits.MatchString(in.Code) {
		fields["code"] = "The code has 6 digits"
	}
	if _, ok := fields["password"]; !ok && len([]rune(in.Password)) < MinPasswordLen {
		fields["password"] = "Use at least 12 characters"
	}
	if len(fields) > 0 {
		return CurrentUser{}, "", &domain.ValidationError{Fields: fields}
	}
	now := s.clock.Now()
	key := "join:" + c.IP
	if s.limiter.Blocked(key, now) {
		return CurrentUser{}, "", domain.ErrTooManyRequests
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return CurrentUser{}, "", err
	}

	var (
		st    Staff
		token string
	)
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		inv, err := s.repo.LiveInviteByCode(ctx, tx, HashCode(in.Code), now)
		if err != nil {
			return err
		}
		if ok, err := s.repo.DepartmentExists(ctx, tx, in.DepartmentID); err != nil {
			return err
		} else if !ok {
			return domain.Invalid("departmentId", "Unknown department")
		}
		if taken, err := s.repo.StaffEmailTaken(ctx, tx, inv.Email, uuid.Nil); err != nil {
			return err
		} else if taken {
			return domain.ErrConflict
		}
		st = Staff{
			ID: s.ids.New(), Name: in.Name, Email: inv.Email, RoleID: inv.RoleID, Role: inv.Role,
			DepartmentID: in.DepartmentID, Shift: "off", LastActiveAt: &now,
		}
		steps := []func() error{
			func() error { return s.repo.InsertStaff(ctx, tx, st, now) },
			func() error { return s.repo.SetPassword(ctx, tx, st.ID, hash, now) },
			func() error { return s.repo.SetPreferences(ctx, tx, DefaultPreferences(st.ID), now) },
			func() error { return s.repo.MarkInviteUsed(ctx, tx, inv.ID, st.ID, now) },
			func() (err error) { token, err = s.openSession(ctx, tx, st.ID, c, now); return err },
			func() error { return s.audit.Record(ctx, tx, actorOf(st).Entry(now, "joined", st.Name)) },
		}
		for _, step := range steps {
			if err := step(); err != nil {
				return err
			}
		}
		return nil
	})
	if errors.Is(err, domain.ErrNotFound) {
		s.limiter.Fail(key, now)
	}
	if err != nil {
		return CurrentUser{}, "", err
	}
	s.limiter.Reset(key)
	if st, err = s.repo.StaffByID(ctx, nil, st.ID); err != nil { // with its role name
		return CurrentUser{}, "", err
	}
	cu, err := s.currentUser(ctx, st)
	return cu, token, err
}

func (s *Service) openSession(ctx context.Context, tx domain.Tx, staffID uuid.UUID, c Client, now time.Time) (string, error) {
	token, hash, err := NewToken()
	if err != nil {
		return "", err
	}
	err = s.repo.InsertSession(ctx, tx, Session{
		ID: s.ids.New(), StaffID: staffID, TokenHash: hash, Device: c.UserAgent,
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(s.cfg.SessionTTL),
	})
	return token, err
}

func actorOf(st Staff) domain.Actor {
	return domain.Actor{StaffID: st.ID, Name: st.Name, Admin: st.Admin}
}

// required returns "Required" for every empty value.
func required(values map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range values {
		if strings.TrimSpace(v) == "" {
			out[k] = "Required"
		}
	}
	return out
}

// DemoSecondFactorCode returns the current TOTP code of the signed-in member's
// factor, a demo aid since demo accounts have no authenticator app. Outside a
// demo node, or without a TOTP factor, it is ErrNotFound.
func (s *Service) DemoSecondFactorCode(ctx context.Context) (string, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return "", err
	}
	if !s.cfg.Demo {
		return "", domain.ErrNotFound
	}
	factors, err := s.repo.TOTPFactors(ctx, nil, a.StaffID)
	if err != nil {
		return "", err
	}
	if len(factors) == 0 {
		return "", domain.ErrNotFound
	}
	return TOTP(factors[0].Secret, s.clock.Now()), nil
}
