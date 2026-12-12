package identity

import (
	"context"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Permission is one grant of a role (FR-ADM-006): an action on an object type within a scope.
type Permission = domain.Grant

var (
	actions     = setOf("create", "read", "verify", "release", "correct", "share")
	objectTypes = setOf("patient", "record", "lab_result", "prescription", "resource", "workflow")
	scopes      = setOf("department", "hospital", "network")
	kinds       = setOf("chu", "eph", "ehs", "epsp", "clinic", "lab", "pharmacy")
	slug        = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

func setOf(vs ...string) map[string]bool {
	m := make(map[string]bool, len(vs))
	for _, v := range vs {
		m[v] = true
	}
	return m
}

func grant(scope, object string, acts ...string) []Permission {
	out := make([]Permission, len(acts))
	for i, a := range acts {
		out[i] = Permission{Action: a, ObjectType: object, Scope: scope}
	}
	return out
}

func grants(gs ...[]Permission) []Permission {
	var out []Permission
	for _, g := range gs {
		out = append(out, g...)
	}
	return out
}

const AdminRole = "Administrator"

// DefaultRoles are created with a new node; the administrator edits them in onboarding and settings.
// Sharing with other hospitals (records, resources) and running or answering workflows need network scope.
var DefaultRoles = []Role{
	{Name: AdminRole, Permissions: grants(
		grant("hospital", "patient", "create", "read", "correct", "share"),
		grant("hospital", "resource", "create", "read", "correct", "release", "share"),
		grant("network", "workflow", "create", "read", "release", "share"),
	)},
	{Name: "Attending physician", Permissions: grants(
		grant("department", "patient", "create", "read", "correct", "share"),
		grant("network", "record", "create", "read", "verify", "correct", "share"),
		grant("department", "lab_result", "read", "verify"),
		grant("department", "prescription", "create", "read", "verify"),
		grant("network", "workflow", "create", "read", "release"),
	)},
	{Name: "Resident", Permissions: grants(
		grant("department", "patient", "create", "read"),
		grant("department", "record", "create", "read"),
		grant("department", "lab_result", "read"),
		grant("department", "prescription", "create", "read"),
	)},
	{Name: "Head nurse", Permissions: grants(
		grant("department", "patient", "create", "read", "correct"),
		grant("department", "record", "create", "read"),
		grant("network", "resource", "create", "read", "correct", "release", "share"),
		grant("network", "workflow", "create", "read"),
	)},
	{Name: "Nurse", Permissions: grants(
		grant("department", "patient", "create", "read", "correct"),
		grant("department", "record", "create", "read"),
		grant("department", "lab_result", "read"),
		grant("department", "resource", "create", "read", "correct"),
	)},
	{Name: "Pharmacist", Permissions: grants(
		grant("hospital", "prescription", "read", "verify", "release"),
		grant("hospital", "resource", "read", "release"),
	)},
	{Name: "Biomedical engineer", Permissions: grants(grant("network", "resource", "create", "read", "correct", "release", "share"))},
	{Name: "Head of blood bank", Permissions: grants(
		grant("network", "resource", "create", "read", "correct", "release", "share"),
		grant("network", "workflow", "read", "release"),
	)},
}

// DefaultPermissions returns the default grants of a role name, or none.
func DefaultPermissions(name string) []Permission {
	for _, r := range DefaultRoles {
		if r.Name == name {
			return r.Permissions
		}
	}
	return []Permission{}
}

type Hospital struct {
	Name, Kind, City, Wilaya string
}

type SetupAdmin struct {
	Name, Title, Email, Password, DepartmentID string
}

type SetupInput struct {
	Hospital    Hospital
	Admin       SetupAdmin
	Departments []Department
}

// SetupNeeded is true while the node has no staff at all.
func (s *Service) SetupNeeded(ctx context.Context) (bool, error) {
	exists, err := s.repo.AnyStaff(ctx, nil)
	return !exists, err
}

// Setup registers the hospital, its departments, the default roles and the first administrator, and opens their
// session. It works only once: as soon as one staff row exists it returns ErrConflict.
func (s *Service) Setup(ctx context.Context, in SetupInput, c Client) (CurrentUser, string, error) {
	in = trimSetup(in)
	fields := validateSetup(in)
	if len(fields) > 0 {
		return CurrentUser{}, "", &domain.ValidationError{Fields: fields}
	}
	hash, err := s.hasher.Hash(in.Admin.Password)
	if err != nil {
		return CurrentUser{}, "", err
	}
	now := s.clock.Now()
	var (
		st    Staff
		token string
	)
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if err := s.repo.LockSetup(ctx, tx); err != nil {
			return err
		}
		if exists, err := s.repo.AnyStaff(ctx, tx); err != nil {
			return err
		} else if exists {
			return domain.ErrConflict
		}
		if err := s.repo.SetupHospital(ctx, tx, in.Hospital, len(in.Departments), now); err != nil {
			return err
		}
		for _, d := range in.Departments {
			if err := s.repo.InsertDepartment(ctx, tx, d); err != nil {
				return err
			}
		}
		var admin Role
		for _, r := range DefaultRoles {
			r.ID = s.ids.New()
			if err := s.repo.InsertRole(ctx, tx, r); err != nil {
				return err
			}
			if r.Name == AdminRole {
				admin = r
			}
		}
		st = Staff{
			ID: s.ids.New(), Name: in.Admin.Name, Title: in.Admin.Title, Email: in.Admin.Email, RoleID: admin.ID, Role: admin.Name,
			DepartmentID: in.Admin.DepartmentID, Shift: "on-shift", Admin: true, LastActiveAt: &now,
		}
		steps := []func() error{
			func() error { return s.repo.InsertStaff(ctx, tx, st, now) },
			func() error { return s.repo.SetPassword(ctx, tx, st.ID, hash, now) },
			func() error { return s.repo.SetPreferences(ctx, tx, DefaultPreferences(st.ID), now) },
			func() (err error) { token, err = s.openSession(ctx, tx, st.ID, c, now); return err },
			func() error { return s.audit.Record(ctx, tx, actorOf(st).Entry(now, "set up", in.Hospital.Name)) },
		}
		for _, step := range steps {
			if err := step(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return CurrentUser{}, "", err
	}
	cu, err := s.currentUser(ctx, st)
	return cu, token, err
}

func trimSetup(in SetupInput) SetupInput {
	h, a := &in.Hospital, &in.Admin
	h.Name, h.City, h.Wilaya = strings.TrimSpace(h.Name), strings.TrimSpace(h.City), strings.TrimSpace(h.Wilaya)
	a.Name, a.Title, a.Email = strings.TrimSpace(a.Name), strings.TrimSpace(a.Title), strings.TrimSpace(a.Email)
	depts := make([]Department, len(in.Departments))
	for i, d := range in.Departments {
		depts[i] = trimDepartment(d)
	}
	in.Departments = depts
	return in
}

func validateSetup(in SetupInput) map[string]string {
	fields := map[string]string{}
	add := func(prefix string, m map[string]string) {
		for k, v := range m {
			fields[prefix+k] = v
		}
	}
	add("hospital.", required(map[string]string{"name": in.Hospital.Name, "city": in.Hospital.City, "wilaya": in.Hospital.Wilaya}))
	if !kinds[in.Hospital.Kind] {
		fields["hospital.kind"] = "Choose the kind of establishment"
	}
	add("admin.", required(map[string]string{"name": in.Admin.Name, "email": in.Admin.Email, "password": in.Admin.Password}))
	if _, ok := fields["admin.email"]; !ok && !validEmail(in.Admin.Email) {
		fields["admin.email"] = "Enter a valid e-mail address"
	}
	if _, ok := fields["admin.password"]; !ok && len([]rune(in.Admin.Password)) < MinPasswordLen {
		fields["admin.password"] = "Use at least 12 characters"
	}
	if len(in.Departments) == 0 {
		fields["departments"] = "Add at least one department"
	}
	seen := map[string]bool{}
	for i, d := range in.Departments {
		add("departments."+strconv.Itoa(i)+".", validateDepartment(d))
		if seen[d.ID] {
			fields["departments."+strconv.Itoa(i)+".id"] = "Two departments have the same id"
		}
		seen[d.ID] = true
	}
	if !seen[in.Admin.DepartmentID] {
		fields["admin.departmentId"] = "Choose one of the departments"
	}
	return fields
}

func trimDepartment(d Department) Department {
	d.ID, d.Name, d.Head, d.Floor = strings.TrimSpace(d.ID), strings.TrimSpace(d.Name), strings.TrimSpace(d.Head), strings.TrimSpace(d.Floor)
	return d
}

func validateDepartment(d Department) map[string]string {
	fields := required(map[string]string{"name": d.Name})
	if !slug.MatchString(d.ID) || len(d.ID) > 40 {
		fields["id"] = "Use lowercase letters, digits and dashes"
	}
	if d.Beds < 0 {
		fields["beds"] = "Cannot be negative"
	}
	return fields
}

func (s *Service) CreateDepartment(ctx context.Context, d Department) (Department, error) {
	a, err := domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "create department")
	if err != nil {
		return Department{}, err
	}
	d = trimDepartment(d)
	if fields := validateDepartment(d); len(fields) > 0 {
		return Department{}, &domain.ValidationError{Fields: fields}
	}
	now := s.clock.Now()
	return d, s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if err := s.repo.InsertDepartment(ctx, tx, d); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "created department", d.Name))
	})
}

type DepartmentPatch struct {
	Name, Head, Floor *string
	Beds              *int
	Closed            *bool   // close (true) or reopen (false)
	ClosedReason      *string // required when closing
}

// setClosed applies a close or reopen and returns the audit action ("" when the closed state did not change).
func setClosed(d *Department, p DepartmentPatch, now time.Time) (string, map[string]string) {
	action := ""
	if p.Closed != nil && *p.Closed != (d.ClosedAt != nil) {
		if *p.Closed {
			d.ClosedAt, action = &now, "closed department"
		} else {
			d.ClosedAt, action = nil, "reopened department"
		}
	}
	if p.ClosedReason != nil {
		d.ClosedReason = strings.TrimSpace(*p.ClosedReason)
	}
	switch {
	case d.ClosedAt == nil:
		d.ClosedReason = "" // a reason only means something while closed
	case d.ClosedReason == "":
		return "", map[string]string{"closedReason": "Say why the department is closed"}
	case len(d.ClosedReason) > 200:
		return "", map[string]string{"closedReason": "Use at most 200 characters"}
	}
	return action, nil
}

func (s *Service) UpdateDepartment(ctx context.Context, id string, p DepartmentPatch) (Department, error) {
	a, err := domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "update department "+id)
	if err != nil {
		return Department{}, err
	}
	now := s.clock.Now()
	var d Department
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if d, err = s.repo.DepartmentByID(ctx, tx, id); err != nil {
			return err
		}
		set(&d.Name, p.Name)
		set(&d.Head, p.Head)
		set(&d.Floor, p.Floor)
		set(&d.Beds, p.Beds)
		d = trimDepartment(d)
		action, closeFields := setClosed(&d, p, now)
		fields := validateDepartment(d)
		maps.Copy(fields, closeFields)
		if len(fields) > 0 {
			return &domain.ValidationError{Fields: fields}
		}
		if err := s.repo.UpdateDepartment(ctx, tx, d); err != nil {
			return err
		}
		if action == "closed department" {
			return s.audit.Record(ctx, tx, a.Entry(now, action, d.Name+": "+d.ClosedReason))
		}
		if action == "" {
			action = "edited department"
		}
		return s.audit.Record(ctx, tx, a.Entry(now, action, d.Name))
	})
	return d, err
}

// DeleteDepartment removes a department; ErrConflict while staff, invites, patients or resources still point at it.
func (s *Service) DeleteDepartment(ctx context.Context, id string) error {
	a, err := domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "delete department "+id)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	return s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		ok, err := s.repo.DeleteDepartment(ctx, tx, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "deleted department", id))
	})
}

func validateRole(r Role) map[string]string {
	fields := required(map[string]string{"name": r.Name})
	for i, p := range r.Permissions {
		if !actions[p.Action] || !objectTypes[p.ObjectType] || !scopes[p.Scope] {
			fields["permissions."+strconv.Itoa(i)] = "Unknown action, object type or scope"
		}
	}
	return fields
}

func (s *Service) CreateRole(ctx context.Context, r Role) (Role, error) {
	a, err := domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "create role")
	if err != nil {
		return Role{}, err
	}
	r.Name, r.ID = strings.TrimSpace(r.Name), s.ids.New()
	if r.Permissions == nil {
		r.Permissions = []Permission{}
	}
	if fields := validateRole(r); len(fields) > 0 {
		return Role{}, &domain.ValidationError{Fields: fields}
	}
	now := s.clock.Now()
	return r, s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if err := s.repo.InsertRole(ctx, tx, r); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "created role", r.Name))
	})
}

type RolePatch struct {
	Name        *string
	Permissions *[]Permission
}

func (s *Service) UpdateRole(ctx context.Context, id uuid.UUID, p RolePatch) (Role, error) {
	a, err := domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "update role "+id.String())
	if err != nil {
		return Role{}, err
	}
	now := s.clock.Now()
	var r Role
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if r, err = s.repo.RoleByID(ctx, tx, id); err != nil {
			return err
		}
		set(&r.Name, trim(p.Name))
		set(&r.Permissions, p.Permissions)
		if r.Permissions == nil {
			r.Permissions = []Permission{}
		}
		if fields := validateRole(r); len(fields) > 0 {
			return &domain.ValidationError{Fields: fields}
		}
		if err := s.repo.UpdateRole(ctx, tx, r); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "edited role", r.Name))
	})
	return r, err
}

// DeleteRole removes a role; ErrConflict while staff or invites hold it.
func (s *Service) DeleteRole(ctx context.Context, id uuid.UUID) error {
	a, err := domain.RequireAdmin(ctx, s.txr, s.audit, s.clock, "delete role "+id.String())
	if err != nil {
		return err
	}
	now := s.clock.Now()
	return s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		r, err := s.repo.RoleByID(ctx, tx, id)
		if err != nil {
			return err
		}
		ok, err := s.repo.DeleteRole(ctx, tx, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "deleted role", r.Name))
	})
}
