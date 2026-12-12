package identity

import (
	"context"
	"errors"
	"net/mail"
	"sort"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

const inviteTTL = 7 * 24 * time.Hour

var locales = map[string]bool{"en": true, "fr": true, "ar": true}

func (s *Service) Me(ctx context.Context) (CurrentUser, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return CurrentUser{}, err
	}
	st, err := s.repo.StaffByID(ctx, nil, a.StaffID)
	if err != nil {
		return CurrentUser{}, err
	}
	return s.currentUser(ctx, st)
}

func (s *Service) currentUser(ctx context.Context, st Staff) (CurrentUser, error) {
	p, err := s.repo.Preferences(ctx, nil, st.ID)
	if errors.Is(err, domain.ErrNotFound) {
		p = DefaultPreferences(st.ID)
	} else if err != nil {
		return CurrentUser{}, err
	}
	role, err := s.repo.RoleByID(ctx, nil, st.RoleID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return CurrentUser{}, err
	}
	return CurrentUser{Staff: st, Locale: p.Locale, Permissions: role.Permissions}, nil
}

type MePatch struct {
	Name, Title, Email, Phone, Locale *string
}

func (s *Service) UpdateMe(ctx context.Context, p MePatch) (CurrentUser, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return CurrentUser{}, err
	}
	fields := map[string]string{}
	if p.Name != nil && strings.TrimSpace(*p.Name) == "" {
		fields["name"] = "Required"
	}
	if p.Email != nil && !validEmail(*p.Email) {
		fields["email"] = "Enter a valid e-mail address"
	}
	if p.Locale != nil && !locales[*p.Locale] {
		fields["locale"] = "Use en, fr or ar"
	}
	if len(fields) > 0 {
		return CurrentUser{}, &domain.ValidationError{Fields: fields}
	}
	now := s.clock.Now()
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		st, err := s.repo.StaffByID(ctx, tx, a.StaffID)
		if err != nil {
			return err
		}
		set(&st.Name, trim(p.Name))
		set(&st.Title, p.Title)
		set(&st.Email, trim(p.Email))
		set(&st.Phone, p.Phone)
		if taken, err := s.repo.StaffEmailTaken(ctx, tx, st.Email, st.ID); err != nil {
			return err
		} else if taken {
			return domain.ErrConflict
		}
		if err := s.repo.UpdateProfile(ctx, tx, st, now); err != nil {
			return err
		}
		if p.Locale != nil {
			prefs, err := s.prefs(ctx, tx, st.ID)
			if err != nil {
				return err
			}
			prefs.Locale = *p.Locale
			if err := s.repo.SetPreferences(ctx, tx, prefs, now); err != nil {
				return err
			}
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "edited profile of", st.Name))
	})
	if err != nil {
		return CurrentUser{}, err
	}
	return s.Me(ctx)
}

func (s *Service) prefs(ctx context.Context, tx domain.Tx, staffID uuid.UUID) (Preferences, error) {
	p, err := s.repo.Preferences(ctx, tx, staffID)
	if errors.Is(err, domain.ErrNotFound) {
		return DefaultPreferences(staffID), nil
	}
	return p, err
}

func (s *Service) ChangePassword(ctx context.Context, current, next string) error {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return err
	}
	if len([]rune(next)) < MinPasswordLen {
		return domain.Invalid("next", "Use at least 12 characters")
	}
	old, err := s.repo.PasswordHash(ctx, nil, a.StaffID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	if !s.hasher.Verify(old, current) {
		return domain.ErrForbidden
	}
	hash, err := s.hasher.Hash(next)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	return s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if err := s.repo.SetPassword(ctx, tx, a.StaffID, hash, now); err != nil {
			return err
		}
		if err := s.repo.RevokeOtherSessions(ctx, tx, a.StaffID, a.SessionID, now); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "changed password of", a.Name))
	})
}

func (s *Service) ListSessions(ctx context.Context) ([]Session, uuid.UUID, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return nil, uuid.Nil, err
	}
	list, err := s.repo.ListSessions(ctx, nil, a.StaffID, s.clock.Now())
	return list, a.SessionID, err
}

func (s *Service) RevokeSession(ctx context.Context, id uuid.UUID) error {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	return s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		ok, err := s.repo.RevokeSession(ctx, tx, id, a.StaffID, now)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "revoked a session of", a.Name))
	})
}

func (s *Service) ListDepartments(ctx context.Context) ([]Department, error) {
	return s.repo.ListDepartments(ctx, nil)
}

func (s *Service) ListRoles(ctx context.Context) ([]Role, error) {
	return s.repo.ListRoles(ctx, nil)
}

func (s *Service) ListStaff(ctx context.Context) ([]Staff, error) {
	list, err := s.repo.ListStaff(ctx, nil)
	if err != nil {
		return nil, err
	}
	invites, err := s.repo.ListLiveInvites(ctx, nil, s.clock.Now())
	if err != nil {
		return nil, err
	}
	for _, inv := range invites {
		list = append(list, pendingStaff(inv))
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list, nil
}

func pendingStaff(inv Invite) Staff {
	return Staff{
		ID: inv.ID, Name: inv.Name, Email: inv.Email, RoleID: inv.RoleID, Role: inv.Role,
		DepartmentID: inv.DepartmentID, Shift: "off", Admin: inv.Admin, Pending: true,
	}
}

type InviteInput struct {
	Name, Email, Role, DepartmentID string
	Admin                           bool
}

func (s *Service) Invite(ctx context.Context, in InviteInput) (Staff, string, error) {
	a, err := domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "invite staff")
	if err != nil {
		return Staff{}, "", err
	}
	in.Name, in.Email = strings.TrimSpace(in.Name), strings.TrimSpace(in.Email)
	fields := required(map[string]string{"name": in.Name, "email": in.Email, "role": in.Role, "departmentId": in.DepartmentID})
	if _, ok := fields["email"]; !ok && !validEmail(in.Email) {
		fields["email"] = "Enter a valid e-mail address"
	}
	if len(fields) > 0 {
		return Staff{}, "", &domain.ValidationError{Fields: fields}
	}
	now := s.clock.Now()
	var (
		inv  Invite
		code string
	)
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		role, dept, err := s.assignment(ctx, tx, in.Role, in.DepartmentID)
		if err != nil {
			return err
		}
		taken, err := s.repo.StaffEmailTaken(ctx, tx, in.Email, uuid.Nil)
		if err != nil {
			return err
		}
		live, err := s.repo.InviteEmailLive(ctx, tx, in.Email, now)
		if err != nil {
			return err
		}
		if taken || live {
			return domain.ErrConflict
		}
		if code, err = s.freeCode(ctx, tx, now); err != nil {
			return err
		}
		by := a.StaffID
		inv = Invite{
			ID: s.ids.New(), Email: in.Email, Name: in.Name, RoleID: role.ID, Role: role.Name, DepartmentID: dept, Admin: in.Admin,
			CodeHash: HashCode(code), InvitedBy: &by, ExpiresAt: now.Add(inviteTTL), CreatedAt: now,
		}
		if err := s.repo.InsertInvite(ctx, tx, inv); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "invited", in.Name+" to "+dept))
	})
	if err != nil {
		return Staff{}, "", err
	}
	if !s.cfg.Demo {
		code = ""
	}
	return pendingStaff(inv), code, nil
}

func (s *Service) freeCode(ctx context.Context, tx domain.Tx, now time.Time) (string, error) {
	for {
		code, err := NewInviteCode()
		if err != nil {
			return "", err
		}
		live, err := s.repo.InviteCodeLive(ctx, tx, HashCode(code), now)
		if err != nil || !live {
			return code, err
		}
	}
}

func (s *Service) assignment(ctx context.Context, tx domain.Tx, roleName, dept string) (Role, string, error) {
	role, err := s.repo.RoleByName(ctx, tx, roleName)
	if errors.Is(err, domain.ErrNotFound) {
		return Role{}, "", domain.Invalid("role", "Unknown role")
	} else if err != nil {
		return Role{}, "", err
	}
	ok, err := s.repo.DepartmentExists(ctx, tx, dept)
	if err != nil {
		return Role{}, "", err
	}
	if !ok {
		return Role{}, "", domain.Invalid("departmentId", "Unknown department")
	}
	return role, dept, nil
}

type StaffPatch struct {
	Role, DepartmentID *string
	Admin              *bool
}

func (s *Service) UpdateStaff(ctx context.Context, id uuid.UUID, p StaffPatch) (Staff, error) {
	a, err := domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "update staff "+id.String())
	if err != nil {
		return Staff{}, err
	}
	if id == a.StaffID && p.Admin != nil && !*p.Admin {
		return Staff{}, domain.ErrForbidden
	}
	now := s.clock.Now()
	var st Staff
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if st, err = s.repo.StaffByID(ctx, tx, id); err != nil {
			return err
		}
		roleName, dept := st.Role, st.DepartmentID
		set(&roleName, p.Role)
		set(&dept, p.DepartmentID)
		role, dept, err := s.assignment(ctx, tx, roleName, dept)
		if err != nil {
			return err
		}
		st.RoleID, st.Role, st.DepartmentID = role.ID, role.Name, dept
		if p.Admin != nil {
			st.Admin = *p.Admin
		}
		if err := s.repo.UpdateAssignment(ctx, tx, st, now); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "changed role of", st.Name+" to "+st.Role))
	})
	return st, err
}

func (s *Service) RemoveStaff(ctx context.Context, id uuid.UUID) error {
	a, err := domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "remove staff "+id.String())
	if err != nil {
		return err
	}
	if id == a.StaffID {
		return domain.ErrForbidden
	}
	now := s.clock.Now()
	return s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		st, err := s.repo.StaffByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.repo.RemoveStaff(ctx, tx, id, now); err != nil {
			return err
		}
		if err := s.repo.RevokeAllSessions(ctx, tx, id, now); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "removed", st.Name))
	})
}

func validEmail(s string) bool {
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Address == strings.TrimSpace(s)
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

func trim(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	return &t
}
