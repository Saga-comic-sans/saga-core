package seed

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain/patients"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// sinceDays turns the mock's medication dates into days before the seeding
// day. The mock's "today" is 11 Dec 2026, so "2 Dec" is 9 days ago.
var sinceDays = map[string]int{"Today": 0, "Yesterday": 1, "2 Dec": 9, "3 Dec": 8, "Cycle 3": 0}

func pgID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

// SeedRecords inserts, for every mock patient, its record versions (the live
// one is the mock's recordHtml), activity, comments, vitals, medications and
// the mock's shares (purpose "Second opinion", 7 days). It runs after
// SeedPatients; a share with this node itself is skipped.
func SeedRecords(ctx context.Context, q *sqlc.Queries, env *Env, self string) error {
	var people []patients.Person
	for _, s := range staff {
		people = append(people, patients.Person{ID: env.id(s.id), Name: s.name})
	}
	names := map[string]string{}
	for _, h := range hospitals {
		names[h.id] = h.name
	}
	node := env.Node
	saidi := env.id("s-saidi")
	y, m, d := env.now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)

	for _, p := range mockPatients() {
		pid, doctor, docID := env.patientID(p.mrn), p.doctor, env.id(p.attending)
		admitted := env.daysAgo(p.admittedDays, p.admittedHour)
		html := recordHTML(p)
		versions := []struct {
			n       int32
			at      time.Time
			author  uuid.UUID
			name    string
			summary string
		}{
			{11, admitted, docID, doctor, "Admission note"},
			{12, env.daysAgo(1, 18), docID, doctor, "Morning round notes"},
			{13, env.minutesAgo(12), docID, doctor, "Treatment updated"},
			{14, env.now, saidi, "Dr. Nadir Saidi", "Editing clinical notes"},
		}
		for _, v := range versions {
			err := q.InsertRecordVersion(ctx, sqlc.InsertRecordVersionParams{
				ID: env.IDs.New(), PatientID: pid, Number: v.n, Html: html, Summary: v.summary,
				AuthorID: pgID(v.author), AuthorName: v.name, CreatedAt: v.at,
			})
			if err != nil {
				return err
			}
		}

		treatment := "treatment"
		if len(p.meds) > 0 {
			treatment = p.meds[0].name
		}
		bed := ""
		if p.bed != "" {
			bed = " · bed " + p.bed
		}
		events := []sqlc.InsertRecordEventParams{
			{Kind: "edit", ActorName: "Dr. Nadir Saidi", Text: "is editing Clinical notes", Meta: ptr("Live on this node"), At: env.now},
			{Kind: "edit", ActorName: doctor, Text: "changed " + treatment + " dose", Meta: ptr("Current treatment"), At: env.minutesAgo(12)},
			{Kind: "lab", ActorName: "Biochemistry", Text: "Lab result received: Troponin I 0.04 ng/mL", Meta: ptr("Lab · auto-imported"), At: env.minutesAgo(64)},
		}
		if p.sharedWith != "" {
			events = append(events, sqlc.InsertRecordEventParams{Kind: "share", ActorName: doctor,
				Text: "Record shared read-only with " + names[p.sharedWith] + " for a second opinion", Meta: ptr("Expires in 6 days"), At: env.daysAgo(1, 16)})
		}
		events = append(events,
			sqlc.InsertRecordEventParams{Kind: "sync", ActorName: node, Text: "Synced to 3 hospitals in the network", Meta: ptr("Yesterday 18:40"), At: env.daysAgo(1, 18)},
			sqlc.InsertRecordEventParams{Kind: "admit", ActorName: doctor, Text: "Admitted to " + p.ward + bed, Meta: ptr(p.dx[1]), At: admitted},
		)
		for _, e := range events {
			e.ID, e.PatientID = env.IDs.New(), pid
			if err := q.InsertRecordEvent(ctx, e); err != nil {
				return err
			}
		}

		if p.index%3 == 0 {
			body := "@" + doctor + " can we adjust the treatment tonight if the 18:00 ECG is clean?"
			err := q.InsertComment(ctx, sqlc.InsertCommentParams{
				ID: env.IDs.New(), PatientID: pid, Section: "Clinical notes", AuthorID: pgID(saidi), AuthorName: "Dr. Nadir Saidi",
				Body: body, Mentions: patients.Mentions(body, people), At: env.minutesAgo(9),
			})
			if err != nil {
				return err
			}
		}

		for _, v := range p.vitals {
			err := q.InsertVital(ctx, sqlc.InsertVitalParams{
				ID: env.IDs.New(), PatientID: pid, Label: v.label, Value: v.value, Unit: v.unit, Range: v.rng, State: v.state, TakenAt: env.now,
			})
			if err != nil {
				return err
			}
		}
		for _, md := range p.meds {
			err := q.InsertMedication(ctx, sqlc.InsertMedicationParams{
				ID: env.IDs.New(), PatientID: pid, Name: md.name, Dose: md.dose, Frequency: md.frequency, PrescribedBy: md.prescribedBy,
				Since: today.AddDate(0, 0, -sinceDays[md.since]),
			})
			if err != nil {
				return err
			}
		}
		// Shares only go to mock hospitals a peer of this network plays.
		peer, isPeer := env.peerID(p.sharedWith)
		if p.sharedWith != "" && p.sharedWith != self && isPeer {
			granted := env.daysAgo(1, 16)
			err := q.InsertShare(ctx, sqlc.InsertShareParams{
				ID: env.IDs.New(), PatientID: pid, PeerID: peer, Purpose: "Second opinion", GrantedBy: pgID(docID),
				GrantedAt: granted, ExpiresAt: granted.Add(patients.DefaultShareTTL),
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func ptr[T any](v T) *T { return &v }
