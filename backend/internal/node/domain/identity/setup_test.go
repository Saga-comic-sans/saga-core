package identity_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/identity"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

type setupRepo struct {
	*fakeRepo
	hospital  identity.Hospital
	depts     []identity.Department
	roleNames []identity.Role
}

func (r *setupRepo) LockSetup(context.Context, domain.Tx) error { return nil }
func (r *setupRepo) AnyStaff(context.Context, domain.Tx) (bool, error) {
	return len(r.staff) > 0, nil
}
func (r *setupRepo) SetupHospital(_ context.Context, _ domain.Tx, h identity.Hospital, _ int, _ time.Time) error {
	r.hospital = h
	return nil
}
func (r *setupRepo) InsertDepartment(_ context.Context, _ domain.Tx, d identity.Department) error {
	r.depts = append(r.depts, d)
	return nil
}
func (r *setupRepo) InsertRole(_ context.Context, _ domain.Tx, ro identity.Role) error {
	r.roleNames = append(r.roleNames, ro)
	return nil
}

func emptyNode() (*identity.Service, *setupRepo) {
	repo := &setupRepo{fakeRepo: newFakeRepo()}
	tx := &fakeTx{}
	clock := &fixedClock{t: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)}
	return identity.NewService(tx, repo, tx, clock, seqIDs{}, identity.Config{SessionTTL: time.Hour}), repo
}

func validSetup() identity.SetupInput {
	return identity.SetupInput{
		Hospital: identity.Hospital{Name: " CHU Alger ", Kind: "chu", City: "Alger", Wilaya: "Alger"},
		Admin: identity.SetupAdmin{
			Name: "Dr. Yacine Haddad", Email: "yacine.haddad@chu-alger.dz", Password: "a-long-password", DepartmentID: "cardiology",
		},
		Departments: []identity.Department{{ID: "cardiology", Name: "Cardiology"}, {ID: "icu", Name: "Intensive care", Beds: 18}},
	}
}

func TestSetup(t *testing.T) {
	t.Parallel()
	svc, repo := emptyNode()
	ctx := context.Background()

	if needed, err := svc.SetupNeeded(ctx); err != nil || !needed {
		t.Fatalf("needed = %v, %v; want true", needed, err)
	}
	cu, token, err := svc.Setup(ctx, validSetup(), identity.Client{})
	if err != nil || token == "" {
		t.Fatalf("setup: %v, token %q", err, token)
	}
	if !cu.Admin || cu.Role != identity.AdminRole || cu.DepartmentID != "cardiology" {
		t.Fatalf("admin = %+v, want an Administrator in cardiology", cu.Staff)
	}
	if repo.hospital.Name != "CHU Alger" || len(repo.depts) != 2 || len(repo.roleNames) != len(identity.DefaultRoles) {
		t.Fatalf("hospital %+v, %d departments, %d roles", repo.hospital, len(repo.depts), len(repo.roleNames))
	}
	if needed, _ := svc.SetupNeeded(ctx); needed {
		t.Fatal("setup still needed after it ran")
	}
	if _, _, err := svc.Setup(ctx, validSetup(), identity.Client{}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second setup = %v, want conflict", err)
	}
}

func TestSetupValidation(t *testing.T) {
	t.Parallel()
	svc, repo := emptyNode()
	in := validSetup()
	in.Hospital.Kind = "castle"
	in.Admin.Password = "short"
	in.Admin.DepartmentID = "oncology"
	in.Departments = append(in.Departments, identity.Department{ID: "Bad Slug", Name: "x"}, identity.Department{ID: "icu", Name: "ICU 2"})

	_, _, err := svc.Setup(context.Background(), in, identity.Client{})
	var v *domain.ValidationError
	if !errors.As(err, &v) {
		t.Fatalf("err = %v, want validation", err)
	}
	for _, k := range []string{"hospital.kind", "admin.password", "admin.departmentId", "departments.2.id", "departments.3.id"} {
		if _, ok := v.Fields[k]; !ok {
			t.Errorf("missing field error %q in %v", k, v.Fields)
		}
	}
	if len(repo.staff) != 0 {
		t.Fatal("a staff row was written despite validation errors")
	}
}

func TestRoleRules(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	repo := &setupRepo{fakeRepo: f.repo}
	svc := identity.NewService(f.tx, repo, f.tx, f.clock, seqIDs{}, identity.Config{SessionTTL: time.Hour})

	if _, err := svc.CreateRole(as(f.nurse), identity.Role{Name: "Lab tech"}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("nurse creating a role = %v, want forbidden", err)
	}
	bad := identity.Role{Name: "Lab tech", Permissions: []identity.Permission{{Action: "fly", ObjectType: "record", Scope: "department"}}}
	var v *domain.ValidationError
	if _, err := svc.CreateRole(as(f.admin), bad); !errors.As(err, &v) || v.Fields["permissions.0"] == "" {
		t.Fatalf("unknown action = %v, want a permissions.0 field error", err)
	}
	ok := identity.Role{Name: " Lab tech ", Permissions: []identity.Permission{{Action: "verify", ObjectType: "lab_result", Scope: "hospital"}}}
	r, err := svc.CreateRole(as(f.admin), ok)
	if err != nil || r.Name != "Lab tech" || r.ID == uuid.Nil || len(repo.roleNames) != 1 {
		t.Fatalf("create = %+v, %v", r, err)
	}
}

func (r *setupRepo) DepartmentByID(_ context.Context, _ domain.Tx, id string) (identity.Department, error) {
	for _, d := range r.depts {
		if d.ID == id {
			return d, nil
		}
	}
	return identity.Department{}, domain.ErrNotFound
}
func (r *setupRepo) UpdateDepartment(_ context.Context, _ domain.Tx, d identity.Department) error {
	for i := range r.depts {
		if r.depts[i].ID == d.ID {
			r.depts[i] = d
		}
	}
	return nil
}

func TestCloseDepartment(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	repo := &setupRepo{fakeRepo: f.repo, depts: []identity.Department{{ID: "icu", Name: "Intensive care"}}}
	svc := identity.NewService(f.tx, repo, f.tx, f.clock, seqIDs{}, identity.Config{SessionTTL: time.Hour})
	yes, no, blank, reason := true, false, " ", " Power cut on floor 3 "
	var v *domain.ValidationError

	if _, err := svc.UpdateDepartment(as(f.nurse), "icu", identity.DepartmentPatch{Closed: &yes, ClosedReason: &reason}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("nurse closing = %v, want forbidden", err)
	}
	if _, err := svc.UpdateDepartment(as(f.admin), "icu", identity.DepartmentPatch{Closed: &yes, ClosedReason: &blank}); !errors.As(err, &v) || v.Fields["closedReason"] == "" {
		t.Fatalf("closing without a reason = %v, want a closedReason field error", err)
	}
	d, err := svc.UpdateDepartment(as(f.admin), "icu", identity.DepartmentPatch{Closed: &yes, ClosedReason: &reason})
	if err != nil || d.ClosedAt == nil || !d.ClosedAt.Equal(f.clock.t) || d.ClosedReason != "Power cut on floor 3" {
		t.Fatalf("close = %+v, %v", d, err)
	}
	if last := f.tx.audit[len(f.tx.audit)-1]; last.Action != "closed department" {
		t.Fatalf("audit = %+v, want closed department", last)
	}
	if _, err := svc.UpdateDepartment(as(f.admin), "icu", identity.DepartmentPatch{ClosedReason: &blank}); !errors.As(err, &v) || v.Fields["closedReason"] == "" {
		t.Fatalf("blanking the reason while closed = %v, want a closedReason field error", err)
	}
	d, err = svc.UpdateDepartment(as(f.admin), "icu", identity.DepartmentPatch{Closed: &no})
	if err != nil || d.ClosedAt != nil || d.ClosedReason != "" {
		t.Fatalf("reopen = %+v, %v", d, err)
	}
	if last := f.tx.audit[len(f.tx.audit)-1]; last.Action != "reopened department" {
		t.Fatalf("audit = %+v, want reopened department", last)
	}
}
