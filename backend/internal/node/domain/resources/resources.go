// Package resources is the resources module: beds, equipment, blood bank and
// pharmacy stock of each department, sharing with the network and loans to
// other hospitals.
package resources

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/platform"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Resource types.
const (
	TypeBed       = "bed"
	TypeEquipment = "equipment"
	TypeBlood     = "blood"
	TypePharmacy  = "pharmacy"
)

// Resource statuses.
const (
	StatusAvailable   = "available"
	StatusInUse       = "in-use"
	StatusMaintenance = "maintenance"
	StatusReserved    = "reserved"
	StatusLow         = "low"
	StatusReady       = "ready"
	StatusOnLoan      = "on-loan"
)

var (
	types    = map[string]bool{TypeBed: true, TypeEquipment: true, TypeBlood: true, TypePharmacy: true}
	statuses = map[string]bool{
		StatusAvailable: true, StatusInUse: true, StatusMaintenance: true, StatusReserved: true,
		StatusLow: true, StatusReady: true, StatusOnLoan: true,
	}
)

// Resource is one bed or device (a unit resource, Quantity nil) or one stock
// line (a quantity resource: blood bank, pharmacy).
type Resource struct {
	ID           uuid.UUID
	HomePeerID   uuid.UUID
	Code         string
	Name         string
	Sub          string
	Type         string
	Group        string
	Location     string
	Status       string
	Quantity     *int
	Threshold    *int // safety stock
	Shared       bool
	DepartmentID string
	UpdatedAt    time.Time
	Version      int
	LoanedTo     *uuid.UUID // borrower of the open loan
}

// IsQuantity reports whether the resource is counted (blood, pharmacy).
func (r Resource) IsQuantity() bool { return r.Type == TypeBlood || r.Type == TypePharmacy }

// unitLevels is the gauge of a unit resource for each status.
var unitLevels = map[string]map[string]struct {
	level int
	label string
}{
	TypeBed: {
		StatusInUse: {100, "Occupied"}, StatusReserved: {20, "Held"}, StatusAvailable: {20, "Free"}, StatusReady: {20, "Free"},
		StatusMaintenance: {40, "Maintenance"}, StatusOnLoan: {100, "On loan"}, StatusLow: {20, "Free"},
	},
	TypeEquipment: {
		StatusAvailable: {20, "Idle"}, StatusInUse: {80, "In use"}, StatusReady: {100, "Ready"}, StatusMaintenance: {40, "Maintenance"},
		StatusReserved: {60, "Reserved"}, StatusOnLoan: {100, "On loan"}, StatusLow: {20, "Idle"},
	},
}

// Level returns the gauge (0-100) and its label. Quantity resources:
// min(100, quantity / (threshold × 2.5) × 100) and "<n> units" (blood) or
// "<n> doses" (pharmacy); unit resources: from the status.
func (r Resource) Level() (int, string) {
	if r.IsQuantity() {
		q := 0
		if r.Quantity != nil {
			q = *r.Quantity
		}
		unit := "doses"
		if r.Type == TypeBlood {
			unit = "units"
		}
		label := fmt.Sprintf("%d %s", q, unit)
		if r.Threshold == nil || *r.Threshold == 0 {
			return 60, label // no safety stock set yet
		}
		return int(math.Min(100, math.Round(float64(q)/(float64(*r.Threshold)*2.5)*100))), label
	}
	if l, ok := unitLevels[r.Type][r.Status]; ok {
		return l.level, l.label
	}
	return 20, r.Status
}

// below reports whether quantity q is under the safety stock.
func (r Resource) below(q int) bool { return r.Threshold != nil && q < *r.Threshold }

// KPIs are the cards above the resource list.
type KPIs struct {
	BedsFree, BedsTotal               int // of the department
	VentilatorsFree, VentilatorsTotal int // of the node
	ONeg, ONegThreshold               int
	Shared, OnLoan                    int // of the department
}

// Summary is a department's resources and KPIs.
type Summary struct {
	Items []Resource
	KPIs  KPIs
}

// Loan lends a resource to another hospital.
type Loan struct {
	ID         uuid.UUID
	ResourceID uuid.UUID
	HospitalID uuid.UUID
	Quantity   int
	DueAt      time.Time
	RunID      *uuid.UUID
	Since      time.Time
	ReturnedAt *time.Time
}

// Repo is what the resources module needs from storage.
type Repo interface {
	DepartmentExists(ctx context.Context, tx domain.Tx, id string) (bool, error)
	NodeSettings(ctx context.Context, tx domain.Tx) (platform.NodeSettings, error)
	Peer(ctx context.Context, tx domain.Tx, id uuid.UUID) (platform.Hospital, error)

	ListResources(ctx context.Context, tx domain.Tx, dept string) ([]Resource, error)
	ResourceKPIs(ctx context.Context, tx domain.Tx, dept string) (KPIs, error)
	// ResourceForUpdate reads a resource and locks it until tx ends.
	ResourceForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (Resource, error)
	SelfPeerID(ctx context.Context, tx domain.Tx) (uuid.UUID, error)
	ResourceCodeTaken(ctx context.Context, tx domain.Tx, home uuid.UUID, code string) (bool, error)
	InsertResource(ctx context.Context, tx domain.Tx, r Resource, at time.Time) error
	// SaveResource writes the mutable fields when the stored version is still
	// r.Version and returns the new version; ErrConflict otherwise.
	SaveResource(ctx context.Context, tx domain.Tx, r Resource, at time.Time) (int, error)
	// RecountSelfCapacity recomputes this node's published capacity on its own peers row.
	RecountSelfCapacity(ctx context.Context, tx domain.Tx, at time.Time) error

	InsertLoan(ctx context.Context, tx domain.Tx, l Loan) error
	LoanForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (Loan, error)
	CloseLoan(ctx context.Context, tx domain.Tx, id uuid.UUID, at time.Time) error
}

// Deps are the collaborators of the module.
type Deps struct {
	Tx       domain.TxRunner
	Repo     Repo
	Audit    domain.Auditor
	Outbox   domain.Outbox
	Publish  domain.Publisher
	Notifier domain.Notifier
	Clock    domain.Clock
	IDs      domain.IDs
}

// Service runs the resources use cases.
type Service struct{ d Deps }

// NewService wires the resources module.
func NewService(d Deps) *Service { return &Service{d: d} }

// List returns the resources and KPIs of dept.
func (s *Service) List(ctx context.Context, dept string) (Summary, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return Summary{}, err
	}
	if err := s.department(ctx, nil, dept); err != nil {
		return Summary{}, err
	}
	items, err := s.d.Repo.ListResources(ctx, nil, dept)
	if err != nil {
		return Summary{}, err
	}
	k, err := s.d.Repo.ResourceKPIs(ctx, nil, dept)
	if err != nil {
		return Summary{}, err
	}
	return Summary{Items: items, KPIs: k}, nil
}

func (s *Service) department(ctx context.Context, tx domain.Tx, dept string) error {
	ok, err := s.d.Repo.DepartmentExists(ctx, tx, dept)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("department %q: %w", dept, domain.ErrNotFound)
	}
	return nil
}

// NewResource is a resource to add.
type NewResource struct {
	Name, Type, Location, DepartmentID string
	Quantity                           *int
	Shared                             *bool // nil: the node's share-by-default for beds and equipment
}

var groups = map[string]string{TypeBed: "Beds · new", TypeEquipment: "Equipment", TypeBlood: "Blood bank", TypePharmacy: "Pharmacy"}

// codeTries bounds the search for a free code.
const codeTries = 20

// Create adds a resource with a code <TYP>-<4 digits> unique on this node.
func (s *Service) Create(ctx context.Context, in NewResource) (Resource, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Resource{}, err
	}
	in.Name, in.Location = strings.TrimSpace(in.Name), strings.TrimSpace(in.Location)
	fields := map[string]string{}
	if in.Name == "" {
		fields["name"] = "Required"
	}
	if in.Location == "" {
		fields["location"] = "Required"
	}
	if !types[in.Type] {
		fields["type"] = "Use bed, equipment, blood or pharmacy"
	}
	quantity := in.Type == TypeBlood || in.Type == TypePharmacy
	switch {
	case quantity && in.Quantity == nil:
		fields["quantity"] = "Required for blood and pharmacy stock"
	case !quantity && in.Quantity != nil:
		fields["quantity"] = "Only blood and pharmacy stock has a quantity"
	case in.Quantity != nil && *in.Quantity < 0:
		fields["quantity"] = "Use 0 or more"
	}
	if len(fields) > 0 {
		return Resource{}, &domain.ValidationError{Fields: fields}
	}
	now := s.d.Clock.Now()
	var out Resource
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if err := s.department(ctx, tx, in.DepartmentID); err != nil {
			return err
		}
		ns, err := s.d.Repo.NodeSettings(ctx, tx)
		if err != nil {
			return err
		}
		home, err := s.d.Repo.SelfPeerID(ctx, tx)
		if err != nil {
			return err
		}
		code, err := s.freeCode(ctx, tx, home, in.Type)
		if err != nil {
			return err
		}
		shared := !quantity && ns.ShareByDefault
		if in.Shared != nil {
			shared = *in.Shared
		}
		out = Resource{
			ID: s.d.IDs.New(), HomePeerID: home, Code: code, Name: in.Name, Sub: "Added on " + ns.Node, Type: in.Type,
			Group: groups[in.Type], Location: in.Location, Status: StatusAvailable, Quantity: in.Quantity, Shared: shared,
			DepartmentID: in.DepartmentID, UpdatedAt: now, Version: 1,
		}
		if err := s.d.Repo.InsertResource(ctx, tx, out, now); err != nil {
			return err
		}
		if shared {
			if err := s.d.Repo.RecountSelfCapacity(ctx, tx, now); err != nil {
				return err
			}
		}
		return s.wrote(ctx, tx, a, now, "added", out)
	})
	return out, err
}

// freeCode draws <TYP>-<4 digits> codes from the id generator until one is free.
func (s *Service) freeCode(ctx context.Context, tx domain.Tx, home uuid.UUID, typ string) (string, error) {
	prefix := strings.ToUpper(typ[:3])
	for range codeTries {
		id := s.d.IDs.New()
		n := binary.BigEndian.Uint32(id[12:16]) % 10000 // random bits of a UUIDv7
		code := fmt.Sprintf("%s-%04d", prefix, n)
		taken, err := s.d.Repo.ResourceCodeTaken(ctx, tx, home, code)
		if err != nil {
			return "", err
		}
		if !taken {
			return code, nil
		}
	}
	return "", fmt.Errorf("no free %s code: %w", prefix, domain.ErrConflict)
}

// Patch changes a resource; nil fields stay.
type Patch struct {
	Status, Location, Sub *string
	Quantity              *int
}

// Update applies p. version, when set, must be the stored one (If-Match).
// Setting a quantity under the safety stock makes the resource low and, when
// it crosses the threshold, raises one alert for the whole node.
func (s *Service) Update(ctx context.Context, id uuid.UUID, version *int, p Patch) (Resource, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Resource{}, err
	}
	fields := map[string]string{}
	if p.Status != nil && (!statuses[*p.Status] || *p.Status == StatusOnLoan) {
		fields["status"] = "Use available, in-use, maintenance, reserved, low or ready; lend it to set on-loan"
	}
	if p.Quantity != nil && *p.Quantity < 0 {
		fields["quantity"] = "Use 0 or more"
	}
	if len(fields) > 0 {
		return Resource{}, &domain.ValidationError{Fields: fields}
	}
	now := s.d.Clock.Now()
	var out Resource
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		r, err := s.d.Repo.ResourceForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if version != nil && *version != r.Version {
			return fmt.Errorf("resource %s is at version %d: %w", id, r.Version, domain.ErrConflict)
		}
		if p.Quantity != nil && !r.IsQuantity() {
			return domain.Invalid("quantity", "Only blood and pharmacy stock has a quantity")
		}
		if p.Status != nil && r.Status == StatusOnLoan && *p.Status != StatusOnLoan {
			return fmt.Errorf("resource %s is on loan; return the loan first: %w", id, domain.ErrConflict)
		}
		if p.Status != nil {
			r.Status = *p.Status
		}
		if p.Location != nil {
			r.Location = strings.TrimSpace(*p.Location)
		}
		if p.Sub != nil {
			r.Sub = *p.Sub
		}
		if p.Quantity != nil {
			if err := s.setQuantity(ctx, tx, &r, *p.Quantity); err != nil {
				return err
			}
		}
		if out, err = s.save(ctx, tx, r, now, false); err != nil {
			return err
		}
		return s.wrote(ctx, tx, a, now, "updated", out)
	})
	return out, err
}

// setQuantity sets r's quantity and status, and raises the low-stock alert
// when the quantity falls under the threshold (not again while it stays under).
func (s *Service) setQuantity(ctx context.Context, tx domain.Tx, r *Resource, q int) error {
	old := 0
	if r.Quantity != nil {
		old = *r.Quantity
	}
	r.Quantity = &q
	switch {
	case r.below(q):
		r.Status = StatusLow
	case r.Status == StatusLow:
		r.Status = StatusAvailable
	}
	if r.Threshold == nil || !r.below(q) || r.below(old) {
		return nil
	}
	unit := "doses"
	if r.Type == TypeBlood {
		unit = "units"
	}
	return s.d.Notifier.Notify(ctx, tx, domain.Notice{
		Kind: domain.NoticeAlert, Title: r.Name + " below safety stock",
		Body: fmt.Sprintf("%s: %d %s (threshold %d).", r.Name, q, unit, *r.Threshold), Href: "/resources",
	})
}

// save writes r; when r is shared (or SetShared just changed that), this
// node's published capacity is recomputed in the same transaction.
func (s *Service) save(ctx context.Context, tx domain.Tx, r Resource, now time.Time, sharingChanged bool) (Resource, error) {
	v, err := s.d.Repo.SaveResource(ctx, tx, r, now)
	if err != nil {
		return Resource{}, err
	}
	r.Version, r.UpdatedAt = v, now
	if r.Shared || sharingChanged {
		if err := s.d.Repo.RecountSelfCapacity(ctx, tx, now); err != nil {
			return Resource{}, err
		}
	}
	return r, nil
}

// wrote records the audit row and announces the change to open tabs.
func (s *Service) wrote(ctx context.Context, tx domain.Tx, a domain.Actor, now time.Time, action string, r Resource) error {
	e := a.Entry(now, action, r.Name)
	e.ObjectType, e.ObjectID = "resource", &r.ID
	if err := s.d.Audit.Record(ctx, tx, e); err != nil {
		return err
	}
	return s.d.Publish.Publish(ctx, tx, domain.Event{Name: domain.EventResource, ID: r.ID})
}

// SharedChanged is the data of the resource.shared_changed outbox event.
type SharedChanged struct {
	ResourceID   uuid.UUID `json:"resourceId"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	Type         string    `json:"type"`
	DepartmentID string    `json:"departmentId"`
	Status       string    `json:"status"`
	Quantity     *int      `json:"quantity,omitempty"`
	Shared       bool      `json:"shared"`
}

// SetShared offers the resource to the network or withdraws it: an outbox
// event for the other hospitals and this node's capacity counters recomputed.
func (s *Service) SetShared(ctx context.Context, id uuid.UUID, shared bool) (Resource, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Resource{}, err
	}
	now := s.d.Clock.Now()
	var out Resource
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		r, err := s.d.Repo.ResourceForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if r.Shared == shared {
			out = r
			return nil
		}
		r.Shared = shared
		if out, err = s.save(ctx, tx, r, now, true); err != nil {
			return err
		}
		if err := s.d.Outbox.Enqueue(ctx, tx, domain.OutboxEvent{
			ID: s.d.IDs.New(), Aggregate: "resource", AggregateID: out.ID, Version: out.Version, Type: "resource.shared_changed", At: now,
			Data: SharedChanged{
				ResourceID: out.ID, Code: out.Code, Name: out.Name, Type: out.Type, DepartmentID: out.DepartmentID,
				Status: out.Status, Quantity: out.Quantity, Shared: out.Shared,
			},
		}); err != nil {
			return err
		}
		action := "withdrew from the network"
		if shared {
			action = "offered to the network"
		}
		return s.wrote(ctx, tx, a, now, action, out)
	})
	return out, err
}

// NewLoan lends a resource to another hospital.
type NewLoan struct {
	HospitalID uuid.UUID
	Quantity   int
	DueAt      time.Time
	RunID      *uuid.UUID
}

// Lend lends a resource: a unit resource goes on-loan, a quantity resource
// loses the lent quantity.
func (s *Service) Lend(ctx context.Context, id uuid.UUID, in NewLoan) (Loan, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Loan{}, err
	}
	now := s.d.Clock.Now()
	fields := map[string]string{}
	if in.Quantity < 1 {
		fields["quantity"] = "Use 1 or more"
	}
	if !in.DueAt.After(now) {
		fields["dueAt"] = "Use a time in the future"
	}
	if len(fields) > 0 {
		return Loan{}, &domain.ValidationError{Fields: fields}
	}
	var out Loan
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		r, err := s.d.Repo.ResourceForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		h, err := s.d.Repo.Peer(ctx, tx, in.HospitalID)
		if err != nil {
			return err
		}
		if h.IsSelf {
			return domain.Invalid("hospitalId", "Lend to another hospital")
		}
		if r.IsQuantity() {
			have := 0
			if r.Quantity != nil {
				have = *r.Quantity
			}
			if in.Quantity > have {
				return fmt.Errorf("only %d in stock: %w", have, domain.ErrConflict)
			}
			if err := s.setQuantity(ctx, tx, &r, have-in.Quantity); err != nil {
				return err
			}
		} else {
			if in.Quantity != 1 {
				return domain.Invalid("quantity", "A bed or a device is lent one at a time")
			}
			if r.Status != StatusAvailable && r.Status != StatusReady {
				return fmt.Errorf("resource %s is %s: %w", r.ID, r.Status, domain.ErrConflict)
			}
			r.Status = StatusOnLoan
		}
		if r, err = s.save(ctx, tx, r, now, false); err != nil {
			return err
		}
		out = Loan{
			ID: s.d.IDs.New(), ResourceID: r.ID, HospitalID: h.ID, Quantity: in.Quantity, DueAt: in.DueAt, RunID: in.RunID, Since: now,
		}
		if err := s.d.Repo.InsertLoan(ctx, tx, out); err != nil {
			return err
		}
		r.Name = r.Name + " to " + h.Name
		return s.wrote(ctx, tx, a, now, "lent", r)
	})
	return out, err
}

// Return closes a loan and gives the resource back: available again, or the
// quantity restored.
func (s *Service) Return(ctx context.Context, loanID uuid.UUID) (Loan, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Loan{}, err
	}
	now := s.d.Clock.Now()
	var out Loan
	err = s.d.Tx.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		l, err := s.d.Repo.LoanForUpdate(ctx, tx, loanID)
		if err != nil {
			return err
		}
		if l.ReturnedAt != nil {
			return fmt.Errorf("loan %s already returned: %w", loanID, domain.ErrConflict)
		}
		r, err := s.d.Repo.ResourceForUpdate(ctx, tx, l.ResourceID)
		if err != nil {
			return err
		}
		if r.IsQuantity() {
			have := 0
			if r.Quantity != nil {
				have = *r.Quantity
			}
			if err := s.setQuantity(ctx, tx, &r, have+l.Quantity); err != nil {
				return err
			}
		} else {
			r.Status = StatusAvailable
		}
		if r, err = s.save(ctx, tx, r, now, false); err != nil {
			return err
		}
		if err := s.d.Repo.CloseLoan(ctx, tx, l.ID, now); err != nil {
			return err
		}
		l.ReturnedAt = &now
		out = l
		return s.wrote(ctx, tx, a, now, "returned", r)
	})
	return out, err
}
