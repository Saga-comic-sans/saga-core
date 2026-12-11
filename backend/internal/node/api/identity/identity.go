// Package identity serves the identity operations: sign-in, join, me, sessions,
// departments, roles and staff. Handlers decode, call the domain and map.
package identity

import (
	"context"
	"time"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/api/request"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/identity"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Identity implements the identity part of gen.StrictServerInterface.
type Identity struct {
	svc   *identity.Service
	clock domain.Clock
}

// New returns the identity handlers.
func New(svc *identity.Service, clock domain.Clock) *Identity {
	return &Identity{svc: svc, clock: clock}
}

func client(ctx context.Context) identity.Client {
	i := request.From(ctx)
	return identity.Client{IP: i.IP, UserAgent: i.UserAgent}
}

// SignIn implements gen.StrictServerInterface.
func (h *Identity) SignIn(ctx context.Context, req gen.SignInRequestObject) (gen.SignInResponseObject, error) {
	cu, token, err := h.svc.SignIn(ctx, req.Body.Email, req.Body.Password, client(ctx))
	if err != nil {
		return nil, err
	}
	cookie := request.SessionCookie(ctx, token)
	return gen.SignIn200JSONResponse{Body: h.currentUser(cu), Headers: gen.SignIn200ResponseHeaders{SetCookie: &cookie}}, nil
}

// SignOut implements gen.StrictServerInterface.
func (h *Identity) SignOut(ctx context.Context, _ gen.SignOutRequestObject) (gen.SignOutResponseObject, error) {
	if err := h.svc.SignOut(ctx); err != nil {
		return nil, err
	}
	cookie := request.SessionCookie(ctx, "")
	return gen.SignOut204Response{Headers: gen.SignOut204ResponseHeaders{SetCookie: &cookie}}, nil
}

// VerifySecondFactor implements gen.StrictServerInterface. WebAuthn assertions
// come with a later issue; only TOTP codes are checked.
func (h *Identity) VerifySecondFactor(ctx context.Context, req gen.VerifySecondFactorRequestObject) (gen.VerifySecondFactorResponseObject, error) {
	if req.Body.Code == nil {
		return nil, domain.Invalid("code", "Enter the 6-digit code from your authenticator app")
	}
	if err := h.svc.VerifySecondFactor(ctx, *req.Body.Code); err != nil {
		return nil, err
	}
	return gen.VerifySecondFactor204Response{}, nil
}

// JoinNode implements gen.StrictServerInterface.
func (h *Identity) JoinNode(ctx context.Context, req gen.JoinNodeRequestObject) (gen.JoinNodeResponseObject, error) {
	b := req.Body
	cu, token, err := h.svc.Join(ctx, identity.JoinInput{Code: b.Code, Name: b.Name, DepartmentID: b.DepartmentId, Password: b.Password}, client(ctx))
	if err != nil {
		return nil, err
	}
	cookie := request.SessionCookie(ctx, token)
	return gen.JoinNode200JSONResponse{Body: h.currentUser(cu), Headers: gen.JoinNode200ResponseHeaders{SetCookie: &cookie}}, nil
}

// GetMe implements gen.StrictServerInterface.
func (h *Identity) GetMe(ctx context.Context, _ gen.GetMeRequestObject) (gen.GetMeResponseObject, error) {
	cu, err := h.svc.Me(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetMe200JSONResponse(h.currentUser(cu)), nil
}

// UpdateMe implements gen.StrictServerInterface. Staff rows carry no version
// yet, so If-Match is not checked.
func (h *Identity) UpdateMe(ctx context.Context, req gen.UpdateMeRequestObject) (gen.UpdateMeResponseObject, error) {
	b := req.Body
	p := identity.MePatch{Name: b.Name, Title: b.Title, Email: b.Email, Phone: b.Phone}
	if b.Locale != nil {
		l := string(*b.Locale)
		p.Locale = &l
	}
	cu, err := h.svc.UpdateMe(ctx, p)
	if err != nil {
		return nil, err
	}
	return gen.UpdateMe200JSONResponse(h.currentUser(cu)), nil
}

// ChangePassword implements gen.StrictServerInterface.
func (h *Identity) ChangePassword(ctx context.Context, req gen.ChangePasswordRequestObject) (gen.ChangePasswordResponseObject, error) {
	if err := h.svc.ChangePassword(ctx, req.Body.Current, req.Body.Next); err != nil {
		return nil, err
	}
	return gen.ChangePassword204Response{}, nil
}

// ListSessions implements gen.StrictServerInterface.
func (h *Identity) ListSessions(ctx context.Context, _ gen.ListSessionsRequestObject) (gen.ListSessionsResponseObject, error) {
	list, current, err := h.svc.ListSessions(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListSessions200JSONResponse, len(list))
	for i, s := range list {
		ua, sf := s.Device, s.SecondFactor
		out[i] = gen.Session{
			Id: s.ID.String(), CreatedAt: s.CreatedAt, LastSeenAt: s.LastSeenAt, UserAgent: &ua,
			Current: s.ID == current, SecondFactor: &sf,
		}
	}
	return out, nil
}

// RevokeSession implements gen.StrictServerInterface.
func (h *Identity) RevokeSession(ctx context.Context, req gen.RevokeSessionRequestObject) (gen.RevokeSessionResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	if err := h.svc.RevokeSession(ctx, id); err != nil {
		return nil, err
	}
	return gen.RevokeSession204Response{}, nil
}

// ListDepartments implements gen.StrictServerInterface.
func (h *Identity) ListDepartments(ctx context.Context, _ gen.ListDepartmentsRequestObject) (gen.ListDepartmentsResponseObject, error) {
	list, err := h.svc.ListDepartments(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListDepartments200JSONResponse, len(list))
	for i, d := range list {
		out[i] = gen.Department{Id: d.ID, Name: d.Name, Head: d.Head, Beds: d.Beds, Floor: d.Floor}
	}
	return out, nil
}

// ListRoles implements gen.StrictServerInterface.
func (h *Identity) ListRoles(ctx context.Context, _ gen.ListRolesRequestObject) (gen.ListRolesResponseObject, error) {
	list, err := h.svc.ListRoles(ctx)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListRoles200JSONResponse, len(list))
	for i, r := range list {
		out[i] = gen.Role{Id: r.ID.String(), Name: r.Name}
	}
	return out, nil
}

// ListStaff implements gen.StrictServerInterface.
func (h *Identity) ListStaff(ctx context.Context, _ gen.ListStaffRequestObject) (gen.ListStaffResponseObject, error) {
	list, err := h.svc.ListStaff(ctx)
	if err != nil {
		return nil, err
	}
	now := h.clock.Now()
	out := make(gen.ListStaff200JSONResponse, len(list))
	for i, s := range list {
		out[i] = toStaff(s, now)
	}
	return out, nil
}

// InviteStaff implements gen.StrictServerInterface.
func (h *Identity) InviteStaff(ctx context.Context, req gen.InviteStaffRequestObject) (gen.InviteStaffResponseObject, error) {
	b := req.Body
	st, code, err := h.svc.Invite(ctx, identity.InviteInput{Name: b.Name, Email: b.Email, Role: b.Role, DepartmentID: b.DepartmentId})
	if err != nil {
		return nil, err
	}
	out := gen.InviteStaff201JSONResponse{Staff: toStaff(st, h.clock.Now())}
	if code != "" {
		out.Code = &code
	}
	return out, nil
}

// UpdateStaff implements gen.StrictServerInterface. Staff rows carry no
// version yet, so If-Match is not checked.
func (h *Identity) UpdateStaff(ctx context.Context, req gen.UpdateStaffRequestObject) (gen.UpdateStaffResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	b := req.Body
	st, err := h.svc.UpdateStaff(ctx, id, identity.StaffPatch{Role: b.Role, DepartmentID: b.DepartmentId, Admin: b.Admin})
	if err != nil {
		return nil, err
	}
	return gen.UpdateStaff200JSONResponse(toStaff(st, h.clock.Now())), nil
}

// RemoveStaff implements gen.StrictServerInterface.
func (h *Identity) RemoveStaff(ctx context.Context, req gen.RemoveStaffRequestObject) (gen.RemoveStaffResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	if err := h.svc.RemoveStaff(ctx, id); err != nil {
		return nil, err
	}
	return gen.RemoveStaff204Response{}, nil
}

// parseID reads a path id; a malformed id cannot name a row, so it is not found.
func parseID(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, domain.ErrNotFound
	}
	return id, nil
}

func toStaff(s identity.Staff, now time.Time) gen.Staff {
	out := gen.Staff{
		Id: s.ID.String(), Name: s.Name, Role: s.Role, DepartmentId: s.DepartmentID, Email: s.Email, Phone: s.Phone,
		Shift: gen.StaffShift(s.Shift), LastActiveMin: s.LastActiveMin(now),
	}
	out.Admin = &s.Admin
	if s.Pending {
		out.Pending = &s.Pending
	}
	return out
}

func (h *Identity) currentUser(cu identity.CurrentUser) gen.CurrentUser {
	s := toStaff(cu.Staff, h.clock.Now())
	return gen.CurrentUser{
		Id: s.Id, Name: s.Name, Role: s.Role, DepartmentId: s.DepartmentId, Email: s.Email, Phone: s.Phone,
		Shift: gen.CurrentUserShift(s.Shift), Admin: s.Admin, LastActiveMin: s.LastActiveMin, Pending: s.Pending,
		Title: cu.Title, Locale: gen.CurrentUserLocale(cu.Locale),
	}
}

// GetDemoSecondFactorCode implements gen.StrictServerInterface.
func (h *Identity) GetDemoSecondFactorCode(ctx context.Context, _ gen.GetDemoSecondFactorCodeRequestObject) (gen.GetDemoSecondFactorCodeResponseObject, error) {
	code, err := h.svc.DemoSecondFactorCode(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetDemoSecondFactorCode200JSONResponse{Code: code}, nil
}
