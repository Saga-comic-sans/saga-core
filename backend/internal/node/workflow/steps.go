package workflow

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/patients"
	"github.com/hikiuzrx/saga/internal/node/domain/resources"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Lookup finds this node's own rows a step names.
type Lookup interface {
	LocalResourceByCode(ctx context.Context, tx domain.Tx, code string) (uuid.UUID, *int, error)
	LocalPatientByMRN(ctx context.Context, tx domain.Tx, mrn string) (uuid.UUID, error)
	StaffIDsByRole(ctx context.Context, tx domain.Tx, role string) ([]uuid.UUID, error)
	// SetRow sets one column of one row this node owns, in tables open to steps.
	SetRow(ctx context.Context, tx domain.Tx, table string, id uuid.UUID, column, value string) error
}

// ServiceSteps runs steps through the domain services, so their validation,
// audit rows, versions and live events apply. The services join the caller's
// transaction.
type ServiceSteps struct {
	Resources *resources.Service
	Patients  *patients.Service
	Lookup    Lookup
	Notifier  domain.Notifier
	Clock     domain.Clock
	// LoanDays is how long a step's loan lasts; 7 when zero.
	LoanDays int
}

func (st ServiceSteps) Run(ctx context.Context, tx domain.Tx, a Action, c StepContext) (string, error) {
	switch a.Kind {
	case StepResource:
		return st.resource(ctx, tx, a, c)
	case StepPatient:
		return st.patient(ctx, tx, a)
	case StepNotify:
		return st.notify(ctx, tx, a, c)
	case StepRow:
		id, err := uuid.Parse(a.Row)
		if err != nil {
			return "", domain.Invalid("actions", fmt.Sprintf("Row id %q is not an id", a.Row))
		}
		if err := st.Lookup.SetRow(ctx, tx, a.Table, id, a.Field, a.Value); err != nil {
			return "", err
		}
		return fmt.Sprintf("Set %s.%s = %q on row %s", a.Table, a.Field, a.Value, id), nil
	}
	return "", domain.Invalid("actions", "Unknown step "+a.Kind)
}

func (st ServiceSteps) resource(ctx context.Context, tx domain.Tx, a Action, c StepContext) (string, error) {
	id, qty, err := st.Lookup.LocalResourceByCode(ctx, tx, a.Resource)
	if err != nil {
		return "", fmt.Errorf("resource %s: %w", a.Resource, err)
	}
	amount := 1
	if a.Op != "status" && a.Value != "" {
		if amount, err = strconv.Atoi(a.Value); err != nil || amount < 1 {
			return "", domain.Invalid("actions", fmt.Sprintf("Quantity %q is not a whole number above 0", a.Value))
		}
	}
	switch a.Op {
	case "status":
		r, err := st.Resources.Update(ctx, id, nil, resources.Patch{Status: &a.Value})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Resource %s %s: status %s", r.Code, r.Name, r.Status), nil
	case "decrease", "increase":
		have := 0
		if qty != nil {
			have = *qty
		}
		next := have + amount
		if a.Op == "decrease" {
			next = have - amount
		}
		if next < 0 {
			return "", fmt.Errorf("resource %s has only %d in stock: %w", a.Resource, have, domain.ErrConflict)
		}
		r, err := st.Resources.Update(ctx, id, nil, resources.Patch{Quantity: &next})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Resource %s %s: stock %d → %d", r.Code, r.Name, have, next), nil
	case "lend":
		days := st.LoanDays
		if days <= 0 {
			days = 7
		}
		run := c.RunID
		l, err := st.Resources.Lend(ctx, id, resources.NewLoan{
			HospitalID: c.Requester, Quantity: amount, DueAt: st.Clock.Now().Add(time.Duration(days) * 24 * time.Hour), RunID: &run,
		})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Resource %s lent to the requester: %d, due %s", a.Resource, l.Quantity, l.DueAt.Format(time.DateOnly)), nil
	}
	return "", domain.Invalid("actions", "Unknown resource operation "+a.Op)
}

func (st ServiceSteps) patient(ctx context.Context, tx domain.Tx, a Action) (string, error) {
	if a.Patient == "" {
		return "", domain.Invalid("actions", "No patient MRN in the run (fill the mrn field)")
	}
	id, err := st.Lookup.LocalPatientByMRN(ctx, tx, a.Patient)
	if err != nil {
		return "", fmt.Errorf("patient %s: %w", a.Patient, err)
	}
	v := a.Value
	var p patients.PatientPatch
	switch a.Op {
	case "status":
		p.Status = &v
	case "ward":
		p.Ward = &v
	case "bed":
		p.Bed, p.BedSet = &v, true
	case "attending":
		p.AttendingID = &v
	case "custom":
		p.Custom = map[string]any{a.Field: v}
	default:
		return "", domain.Invalid("actions", "Unknown patient operation "+a.Op)
	}
	if _, err := st.Patients.Update(ctx, id, nil, p); err != nil {
		return "", err
	}
	what := a.Op
	if a.Op == "custom" {
		what = a.Field
	}
	return fmt.Sprintf("Patient %s: %s = %q", a.Patient, what, v), nil
}

func (st ServiceSteps) notify(ctx context.Context, tx domain.Tx, a Action, c StepContext) (string, error) {
	run := c.RunID
	n := domain.Notice{Kind: domain.NoticeRequest, Title: c.Title, Body: a.Message, Href: "/workflows", RunID: &run}
	if a.Role == "" {
		n.StaffID = c.Launcher // nil on a target: the whole hospital
		return "Notified " + map[bool]string{true: "the launcher", false: "this hospital"}[c.Launcher != nil], st.Notifier.Notify(ctx, tx, n)
	}
	ids, err := st.Lookup.StaffIDsByRole(ctx, tx, a.Role)
	if err != nil {
		return "", err
	}
	for _, id := range ids {
		n.StaffID = &id
		if err := st.Notifier.Notify(ctx, tx, n); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("Notified %d %s", len(ids), a.Role), nil
}
