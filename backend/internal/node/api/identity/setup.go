package identity

import (
	"context"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/api/request"
	"github.com/hikiuzrx/saga/internal/node/domain/identity"
)

func (h *Identity) GetSetup(ctx context.Context, _ gen.GetSetupRequestObject) (gen.GetSetupResponseObject, error) {
	needed, err := h.svc.SetupNeeded(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetSetup200JSONResponse{Needed: needed}, nil
}

func (h *Identity) SetupNode(ctx context.Context, req gen.SetupNodeRequestObject) (gen.SetupNodeResponseObject, error) {
	b := req.Body
	in := identity.SetupInput{
		Hospital: identity.Hospital{Name: b.Hospital.Name, Kind: string(b.Hospital.Kind), City: b.Hospital.City, Wilaya: b.Hospital.Wilaya},
		Admin: identity.SetupAdmin{
			Name: b.Admin.Name, Title: deref(b.Admin.Title), Email: b.Admin.Email, Password: b.Admin.Password, DepartmentID: b.Admin.DepartmentId,
		},
		Departments: make([]identity.Department, len(b.Departments)),
	}
	for i, d := range b.Departments {
		in.Departments[i] = fromDepartmentInput(d)
	}
	cu, token, err := h.svc.Setup(ctx, in, client(ctx))
	if err != nil {
		return nil, err
	}
	cookie := request.SessionCookie(ctx, token)
	return gen.SetupNode200JSONResponse{Body: h.currentUser(cu), Headers: gen.SetupNode200ResponseHeaders{SetCookie: &cookie}}, nil
}

func (h *Identity) CreateDepartment(ctx context.Context, req gen.CreateDepartmentRequestObject) (gen.CreateDepartmentResponseObject, error) {
	d, err := h.svc.CreateDepartment(ctx, fromDepartmentInput(*req.Body))
	if err != nil {
		return nil, err
	}
	return gen.CreateDepartment201JSONResponse(toDepartment(d)), nil
}

func (h *Identity) UpdateDepartment(ctx context.Context, req gen.UpdateDepartmentRequestObject) (gen.UpdateDepartmentResponseObject, error) {
	b := req.Body
	d, err := h.svc.UpdateDepartment(ctx, req.Dept, identity.DepartmentPatch{Name: b.Name, Head: b.Head, Floor: b.Floor, Beds: b.Beds, Closed: b.Closed, ClosedReason: b.ClosedReason})
	if err != nil {
		return nil, err
	}
	return gen.UpdateDepartment200JSONResponse(toDepartment(d)), nil
}

func (h *Identity) DeleteDepartment(ctx context.Context, req gen.DeleteDepartmentRequestObject) (gen.DeleteDepartmentResponseObject, error) {
	if err := h.svc.DeleteDepartment(ctx, req.Dept); err != nil {
		return nil, err
	}
	return gen.DeleteDepartment204Response{}, nil
}

func (h *Identity) CreateRole(ctx context.Context, req gen.CreateRoleRequestObject) (gen.CreateRoleResponseObject, error) {
	r, err := h.svc.CreateRole(ctx, identity.Role{Name: req.Body.Name, Permissions: fromPermissions(req.Body.Permissions)})
	if err != nil {
		return nil, err
	}
	return gen.CreateRole201JSONResponse(toRole(r)), nil
}

func (h *Identity) UpdateRole(ctx context.Context, req gen.UpdateRoleRequestObject) (gen.UpdateRoleResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	p := identity.RolePatch{Name: req.Body.Name}
	if req.Body.Permissions != nil {
		perms := fromPermissions(*req.Body.Permissions)
		p.Permissions = &perms
	}
	r, err := h.svc.UpdateRole(ctx, id, p)
	if err != nil {
		return nil, err
	}
	return gen.UpdateRole200JSONResponse(toRole(r)), nil
}

func (h *Identity) DeleteRole(ctx context.Context, req gen.DeleteRoleRequestObject) (gen.DeleteRoleResponseObject, error) {
	id, err := parseID(req.Id)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteRole(ctx, id); err != nil {
		return nil, err
	}
	return gen.DeleteRole204Response{}, nil
}

func fromDepartmentInput(d gen.DepartmentInput) identity.Department {
	out := identity.Department{ID: d.Id, Name: d.Name, Head: deref(d.Head), Floor: deref(d.Floor)}
	if d.Beds != nil {
		out.Beds = *d.Beds
	}
	return out
}

func toDepartment(d identity.Department) gen.Department {
	return gen.Department{
		Id: d.ID, Name: d.Name, Head: d.Head, Beds: d.Beds, Floor: d.Floor,
		Closed: d.ClosedAt != nil, ClosedAt: d.ClosedAt, ClosedReason: d.ClosedReason,
	}
}

func fromPermissions(ps []gen.Permission) []identity.Permission {
	out := make([]identity.Permission, len(ps))
	for i, p := range ps {
		out[i] = identity.Permission{Action: string(p.Action), ObjectType: string(p.ObjectType), Scope: string(p.Scope)}
	}
	return out
}

func toRole(r identity.Role) gen.Role {
	return gen.Role{Id: r.ID.String(), Name: r.Name, Permissions: toPermissions(r.Permissions)}
}

func toPermissions(ps []identity.Permission) []gen.Permission {
	out := make([]gen.Permission, len(ps))
	for i, p := range ps {
		out[i] = gen.Permission{
			Action: gen.PermissionAction(p.Action), ObjectType: gen.PermissionObjectType(p.ObjectType), Scope: gen.PermissionScope(p.Scope),
		}
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
