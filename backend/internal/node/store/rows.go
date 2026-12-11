package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// stepTables are the business tables a workflow row step may change. Identity,
// credentials, sessions, roles, audit, messaging, sharing, signed record
// versions and the workflows themselves are left out on purpose: a step must
// not grant access, rewrite history or bypass signing.
var stepTables = []string{
	"patients", "resources", "loans", "departments", "medications", "vitals", "comments", "patient_columns",
	"surveillance_alerts",
}

// stepLockedColumns are kept by the node itself, or identify a person or
// link rows (identity, merges, ownership, authorship): a step must not rewrite
// who a patient is or who did what.
var stepLockedColumns = []string{
	"id", "version", "origin_peer_id", "created_at", "updated_at", "hlc",
	"mrn", "nin", "first_name", "last_name", "sex", "dob", "phone", "identity_status", "merged_into_id",
	"patient_id", "author_id", "staff_id", "taken_by", "prescribed_by", "resource_id", "to_peer_id", "run_id",
}

// SetRow sets one column of one row this node owns. The table and the column
// are checked against the catalogue and quoted as identifiers; the value is a
// parameter cast to the column's type. This is the one place that builds SQL
// at run time (the guide's sqlc rule cannot express a column chosen by a
// workflow).
func (s *Store) SetRow(ctx context.Context, tx domain.Tx, table string, id uuid.UUID, column, value string) error {
	if !slices.Contains(stepTables, table) {
		return domain.Invalid("actions", fmt.Sprintf("Table %q is not open to workflow steps (open: %s)", table, strings.Join(stepTables, ", ")))
	}
	if slices.Contains(stepLockedColumns, column) {
		return domain.Invalid("actions", fmt.Sprintf("Column %q is kept by the node", column))
	}
	q := s.Q(tx)
	typ, err := q.ColumnType(ctx, sqlc.ColumnTypeParams{TableName: table, ColumnName: column})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Invalid("actions", fmt.Sprintf("%s has no column %q", table, column))
	}
	if err != nil {
		return mapErr(err)
	}
	has := func(c string) (bool, error) {
		_, err := q.ColumnType(ctx, sqlc.ColumnTypeParams{TableName: table, ColumnName: c})
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return err == nil, err
	}
	set := pgx.Identifier{column}.Sanitize() + " = $1::" + pgx.Identifier{typ}.Sanitize()
	where := " WHERE id = $2"
	for _, c := range []struct{ col, set, where string }{
		{"version", ", version = version + 1", ""},
		{"updated_at", ", updated_at = now()", ""},
		{"origin_peer_id", "", " AND origin_peer_id IS NULL"}, // single writer: never another hospital's row
	} {
		ok, err := has(c.col)
		if err != nil {
			return mapErr(err)
		}
		if ok {
			set, where = set+c.set, where+c.where
		}
	}
	t, ok := tx.(pgx.Tx)
	if !ok {
		return errors.New("rows: SetRow needs the caller's transaction")
	}
	tag, err := t.Exec(ctx, "UPDATE "+pgx.Identifier{table}.Sanitize()+" SET "+set+where, value, id)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && (strings.HasPrefix(pg.Code, "22") || strings.HasPrefix(pg.Code, "23")) {
		return domain.Invalid("actions", fmt.Sprintf("%s.%s cannot take %q: %s", table, column, value, pg.Message))
	}
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%s row %s (owned by this hospital): %w", table, id, domain.ErrNotFound)
	}
	return nil
}
