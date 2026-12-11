package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/resources"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

func toResource(r sqlc.Resource, loanedTo uuid.UUID) resources.Resource {
	out := resources.Resource{
		ID: r.ID, HomePeerID: r.HomePeerID, Code: r.Code, Name: r.Name, Sub: r.Sub, Type: r.Type, Group: r.Group,
		Location: r.Location, Status: r.Status, Quantity: intPtr(r.Quantity), Threshold: intPtr(r.Threshold),
		Shared: r.Shared, DepartmentID: r.DepartmentID, UpdatedAt: r.UpdatedAt, Version: int(r.Version),
	}
	if loanedTo != uuid.Nil {
		out.LoanedTo = &loanedTo
	}
	return out
}

func intPtr(v *int32) *int {
	if v == nil {
		return nil
	}
	i := int(*v)
	return &i
}

func int32Ptr(v *int) *int32 {
	if v == nil {
		return nil
	}
	i := int32(*v)
	return &i
}

// ListResources implements resources.Repo.
func (s *Store) ListResources(ctx context.Context, tx domain.Tx, dept string) ([]resources.Resource, error) {
	rows, err := s.Q(tx).ListDepartmentResources(ctx, dept)
	out := make([]resources.Resource, len(rows))
	for i, r := range rows {
		out[i] = toResource(sqlc.Resource{
			ID: r.ID, HomePeerID: r.HomePeerID, DepartmentID: r.DepartmentID, Code: r.Code, Name: r.Name, Sub: r.Sub,
			Type: r.Type, Group: r.Group, Location: r.Location, Status: r.Status, Quantity: r.Quantity, Threshold: r.Threshold,
			Shared: r.Shared, Version: r.Version, UpdatedAt: r.UpdatedAt,
		}, r.LoanedTo)
	}
	return out, mapErr(err)
}

// ResourceKPIs implements resources.Repo.
func (s *Store) ResourceKPIs(ctx context.Context, tx domain.Tx, dept string) (resources.KPIs, error) {
	k, err := s.Q(tx).ResourceKPIs(ctx, dept)
	return resources.KPIs{
		BedsFree: int(k.BedsFree), BedsTotal: int(k.BedsTotal), VentilatorsFree: int(k.VentilatorsFree),
		VentilatorsTotal: int(k.VentilatorsTotal), ONeg: int(k.ONeg), ONegThreshold: int(k.ONegThreshold),
		Shared: int(k.Shared), OnLoan: int(k.OnLoan),
	}, mapErr(err)
}

// ResourceForUpdate implements resources.Repo.
func (s *Store) ResourceForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (resources.Resource, error) {
	q := s.Q(tx)
	if err := q.LockResource(ctx, id); err != nil {
		return resources.Resource{}, mapErr(err)
	}
	r, err := q.GetResource(ctx, id)
	if err != nil {
		return resources.Resource{}, mapErr(err)
	}
	return toResource(sqlc.Resource{
		ID: r.ID, HomePeerID: r.HomePeerID, DepartmentID: r.DepartmentID, Code: r.Code, Name: r.Name, Sub: r.Sub,
		Type: r.Type, Group: r.Group, Location: r.Location, Status: r.Status, Quantity: r.Quantity, Threshold: r.Threshold,
		Shared: r.Shared, Version: r.Version, UpdatedAt: r.UpdatedAt,
	}, r.LoanedTo), nil
}

// SelfPeerID implements resources.Repo.
func (s *Store) SelfPeerID(ctx context.Context, tx domain.Tx) (uuid.UUID, error) {
	id, err := s.Q(tx).SelfPeerID(ctx)
	return id, mapErr(err)
}

// ResourceCodeTaken implements resources.Repo.
func (s *Store) ResourceCodeTaken(ctx context.Context, tx domain.Tx, home uuid.UUID, code string) (bool, error) {
	ok, err := s.Q(tx).ResourceCodeTaken(ctx, sqlc.ResourceCodeTakenParams{HomePeerID: home, Code: code})
	return ok, mapErr(err)
}

// InsertResource implements resources.Repo.
func (s *Store) InsertResource(ctx context.Context, tx domain.Tx, r resources.Resource, now time.Time) error {
	return mapErr(s.Q(tx).InsertResource(ctx, sqlc.InsertResourceParams{
		ID: r.ID, HomePeerID: r.HomePeerID, DepartmentID: r.DepartmentID, Code: r.Code, Name: r.Name, Sub: r.Sub,
		Type: r.Type, Group: r.Group, Location: r.Location, Status: r.Status, Quantity: int32Ptr(r.Quantity),
		Threshold: int32Ptr(r.Threshold), Shared: r.Shared, Hlc: domain.HLC(now), CreatedAt: now,
	}))
}

// SaveResource implements resources.Repo.
func (s *Store) SaveResource(ctx context.Context, tx domain.Tx, r resources.Resource, now time.Time) (int, error) {
	n, err := s.Q(tx).UpdateResource(ctx, sqlc.UpdateResourceParams{
		ID: r.ID, Version: int32(r.Version), Sub: r.Sub, Location: r.Location, Status: r.Status,
		Quantity: int32Ptr(r.Quantity), Shared: r.Shared, Hlc: domain.HLC(now), UpdatedAt: now,
	})
	if err != nil {
		return 0, mapErr(err)
	}
	if n == 0 {
		return 0, fmt.Errorf("resource %s changed meanwhile: %w", r.ID, domain.ErrConflict)
	}
	return r.Version + 1, nil
}

// RecountSelfCapacity implements resources.Repo.
func (s *Store) RecountSelfCapacity(ctx context.Context, tx domain.Tx, now time.Time) error {
	return mapErr(s.Q(tx).RecountSelfCapacity(ctx, now))
}

// InsertLoan implements resources.Repo.
func (s *Store) InsertLoan(ctx context.Context, tx domain.Tx, l resources.Loan) error {
	return mapErr(s.Q(tx).InsertLoan(ctx, sqlc.InsertLoanParams{
		ID: l.ID, ResourceID: l.ResourceID, ToPeerID: l.HospitalID, Quantity: int32(l.Quantity),
		RunID: pgUUID(l.RunID), Since: l.Since, DueAt: at(l.DueAt),
	}))
}

// LoanForUpdate implements resources.Repo.
func (s *Store) LoanForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (resources.Loan, error) {
	l, err := s.Q(tx).GetLoanForUpdate(ctx, id)
	if err != nil {
		return resources.Loan{}, mapErr(err)
	}
	out := resources.Loan{
		ID: l.ID, ResourceID: l.ResourceID, HospitalID: l.ToPeerID, Quantity: int(l.Quantity),
		RunID: fromPgUUID(l.RunID), Since: l.Since, ReturnedAt: fromPgTime(l.ReturnedAt),
	}
	if l.DueAt.Valid {
		out.DueAt = l.DueAt.Time
	}
	return out, nil
}

// CloseLoan implements resources.Repo.
func (s *Store) CloseLoan(ctx context.Context, tx domain.Tx, id uuid.UUID, now time.Time) error {
	return mapErr(s.Q(tx).CloseLoan(ctx, sqlc.CloseLoanParams{ID: id, ReturnedAt: pgtype.Timestamptz{Time: now, Valid: true}}))
}
