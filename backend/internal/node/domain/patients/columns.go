package patients

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/hikiuzrx/saga/internal/node/domain"
)

var columnTypes = map[string]bool{"text": true, "number": true, "date": true, "select": true, "person": true, "file": true, "checkbox": true}

var nonKey = regexp.MustCompile(`[^a-z0-9]+`)

// ColumnKey derives a column key from its label like the mock: "CNAS no." -> "cnas-no".
func ColumnKey(label string) string {
	return strings.Trim(nonKey.ReplaceAllString(strings.ToLower(label), "-"), "-")
}

// Columns returns a department's columns by position.
func (s *Service) Columns(ctx context.Context, dept string) ([]Column, error) {
	if _, err := s.repo.Department(ctx, nil, dept); err != nil {
		return nil, err
	}
	return s.repo.Columns(ctx, nil, dept)
}

// NewColumn is the add-column form.
type NewColumn struct {
	Label, Type      string
	Required, Shared bool
	Format           *string
	Options          []string
}

// AddColumn adds a custom column; every patient of the department gets null
// for it. Only an admin or the head of the department may change columns.
func (s *Service) AddColumn(ctx context.Context, dept string, in NewColumn) (Column, error) {
	in.Label = strings.TrimSpace(in.Label)
	a, err := s.requireSchemaEditor(ctx, dept, "add a column to "+dept)
	if err != nil {
		return Column{}, err
	}
	fields := map[string]string{}
	if in.Label == "" {
		fields["label"] = "Required"
	}
	if !columnTypes[in.Type] {
		fields["type"] = "Unknown column type"
	}
	if len(fields) > 0 {
		return Column{}, &domain.ValidationError{Fields: fields}
	}
	now := s.clock.Now()
	var c Column
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		base := ColumnKey(in.Label)
		if base == "" {
			base = "col"
		}
		key := base
		for n := 2; ; n++ {
			taken, err := s.repo.ColumnKeyTaken(ctx, tx, dept, key)
			if err != nil {
				return err
			}
			if !taken {
				break
			}
			key = base + "-" + strconv.Itoa(n)
		}
		pos, err := s.repo.NextColumnPosition(ctx, tx, dept)
		if err != nil {
			return err
		}
		c = Column{Key: key, Label: in.Label, Type: in.Type, Visible: true, Required: in.Required, Share: in.Shared,
			Format: in.Format, Options: in.Options, Position: pos}
		if err := s.repo.InsertColumn(ctx, tx, dept, c, now); err != nil {
			return err
		}
		if err := s.repo.AddCustomKey(ctx, tx, dept, key); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "added column", in.Label+" ("+in.Type+") to the "+dept+" patient schema"))
	})
	return c, err
}

// ColumnPatch changes a column; nil fields stay.
type ColumnPatch struct {
	Label                     *string
	Visible, Required, Shared *bool
	Position                  *int
}

// UpdateColumn changes a column.
func (s *Service) UpdateColumn(ctx context.Context, dept, key string, p ColumnPatch) (Column, error) {
	a, err := s.requireSchemaEditor(ctx, dept, "change column "+key+" of "+dept)
	if err != nil {
		return Column{}, err
	}
	if p.Label != nil && strings.TrimSpace(*p.Label) == "" {
		return Column{}, domain.Invalid("label", "Required")
	}
	if p.Position != nil && *p.Position < 0 {
		return Column{}, domain.Invalid("position", "Use 0 or more")
	}
	now := s.clock.Now()
	var c Column
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if c, err = s.repo.Column(ctx, tx, dept, key); err != nil {
			return err
		}
		if p.Label != nil {
			c.Label = strings.TrimSpace(*p.Label)
		}
		set(&c.Visible, p.Visible)
		set(&c.Required, p.Required)
		set(&c.Share, p.Shared)
		set(&c.Position, p.Position)
		if err := s.repo.UpdateColumn(ctx, tx, dept, c); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "changed column", c.Label+" of the "+dept+" patient schema"))
	})
	return c, err
}

// RemoveColumn removes a custom column; built-in columns cannot go
// (domain.ErrNotAllowed). Patients keep their values.
func (s *Service) RemoveColumn(ctx context.Context, dept, key string) error {
	a, err := s.requireSchemaEditor(ctx, dept, "remove column "+key+" of "+dept)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	return s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		c, err := s.repo.Column(ctx, tx, dept, key)
		if err != nil {
			return err
		}
		if c.BuiltIn {
			return domain.ErrNotAllowed
		}
		if err := s.repo.DeleteColumn(ctx, tx, dept, key); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "removed column", c.Label+" from the "+dept+" patient schema"))
	})
}

// requireSchemaEditor returns the actor when they are an admin or the head of
// dept; otherwise it records a deny row and returns ErrForbidden.
func (s *Service) requireSchemaEditor(ctx context.Context, dept, what string) (domain.Actor, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return domain.Actor{}, err
	}
	d, err := s.repo.Department(ctx, nil, dept)
	if err != nil {
		return domain.Actor{}, err
	}
	if a.Admin || d.Head == a.Name {
		return a, nil
	}
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		return s.audit.Record(ctx, tx, a.Entry(s.clock.Now(), "deny", what))
	})
	return domain.Actor{}, errors.Join(domain.ErrForbidden, err)
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}
