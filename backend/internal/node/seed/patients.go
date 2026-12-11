package seed

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// patientID is the UUID of a mock patient (p-0042-7781 in the mock).
func (e *Env) patientID(mrn string) uuid.UUID { return e.id("p-" + mrn) }

// SeedPatients inserts the patient columns of every department and the 242
// mock patients, owned by this node (self is the mock id of this hospital).
// It runs after SeedPlatform and SeedIdentity.
func SeedPatients(ctx context.Context, q *sqlc.Queries, env *Env, self string) error {
	for _, d := range departments {
		for i, c := range defaultColumns {
			var format *string
			if c.format != "" {
				format = &c.format
			}
			err := q.InsertColumn(ctx, sqlc.InsertColumnParams{
				DepartmentID: d.ID, Key: c.key, Label: c.label, Type: c.typ, BuiltIn: c.builtIn, Visible: true,
				ShareWithNetwork: c.shared, Format: format, Position: int32(i), CreatedAt: env.now,
			})
			if err != nil {
				return err
			}
		}
	}
	for _, p := range mockPatients() {
		custom, err := json.Marshal(map[string]any{"cnas": p.cnas})
		if err != nil {
			return err
		}
		var bed *string
		if p.bed != "" {
			bed = &p.bed
		}
		updated := env.minutesAgo(p.updatedMinAgo)
		if p.dept == "cardiology" && p.index < len(featuredPatients) {
			// The mock lists the Figma patients first; here the default order is
			// last updated first, so they are the most recently updated.
			updated = env.now.Add(-time.Duration(p.index) * time.Second)
		}
		err = q.InsertPatient(ctx, sqlc.InsertPatientParams{
			ID: env.patientID(p.mrn), HomePeerID: env.id(self), Mrn: p.mrn, FirstName: p.first, LastName: p.last, Sex: p.sex,
			Dob:       time.Date(2026-p.age, time.Month(p.dobMonth+1), p.dobDay, 0, 0, 0, 0, time.UTC),
			BloodType: p.blood, Phone: p.phone, Wilaya: p.wilaya, Allergies: nonNilStrings(p.allergies), DepartmentID: p.dept,
			Ward: p.ward, Bed: bed, AttendingID: pgtype.UUID{Bytes: env.id(p.attending), Valid: true}, Status: p.status,
			AdmittedAt: env.daysAgo(p.admittedDays, p.admittedHour), Reason: p.reason, DiagnosisCode: p.dx[0], DiagnosisLabel: p.dx[1],
			Custom: custom, CreatedAt: env.now, UpdatedAt: updated,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
