package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/assistant"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// ---------------------------------------------------------------- threads (assistant.Repo)

func toThread(t sqlc.AssistantThread) assistant.Thread {
	return assistant.Thread{
		ID: t.ID, StaffID: t.StaffID, Title: t.Title, PatientID: fromPgUUID(t.PatientID),
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, Messages: []assistant.Message{},
	}
}

// sourceJSON is the stored shape of assistant_messages.sources.
type sourceJSON struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Label string `json:"label"`
	Sub   string `json:"sub"`
}

// ListThreads implements assistant.Repo.
func (s *Store) ListThreads(ctx context.Context, tx domain.Tx, staffID uuid.UUID) ([]assistant.Thread, error) {
	rows, err := s.Q(tx).ListAssistantThreads(ctx, staffID)
	out := make([]assistant.Thread, len(rows))
	for i, t := range rows {
		out[i] = toThread(t)
	}
	return out, mapErr(err)
}

// Thread implements assistant.Repo.
func (s *Store) Thread(ctx context.Context, tx domain.Tx, id, staffID uuid.UUID) (assistant.Thread, error) {
	q := s.Q(tx)
	t, err := q.GetAssistantThread(ctx, sqlc.GetAssistantThreadParams{ID: id, StaffID: staffID})
	if err != nil {
		return assistant.Thread{}, mapErr(err)
	}
	rows, err := q.ListAssistantMessages(ctx, id)
	if err != nil {
		return assistant.Thread{}, mapErr(err)
	}
	out := toThread(t)
	for _, m := range rows {
		msg := assistant.Message{ID: m.ID, Role: m.Role, Text: m.Text, At: m.At}
		var src []sourceJSON
		if err := json.Unmarshal(m.Sources, &src); err != nil {
			return assistant.Thread{}, fmt.Errorf("message %s sources: %w", m.ID, err)
		}
		for _, x := range src {
			msg.Sources = append(msg.Sources, assistant.Source{Kind: x.Kind, ID: x.ID, Label: x.Label, Sub: x.Sub})
		}
		if err := json.Unmarshal(m.Components, &msg.Components); err != nil {
			return assistant.Thread{}, fmt.Errorf("message %s components: %w", m.ID, err)
		}
		out.Messages = append(out.Messages, msg)
	}
	return out, nil
}

// InsertThread implements assistant.Repo.
func (s *Store) InsertThread(ctx context.Context, tx domain.Tx, t assistant.Thread) error {
	return mapErr(s.Q(tx).InsertAssistantThread(ctx, sqlc.InsertAssistantThreadParams{
		ID: t.ID, StaffID: t.StaffID, Title: t.Title, PatientID: pgUUID(t.PatientID), CreatedAt: t.CreatedAt,
	}))
}

// TouchThread implements assistant.Repo.
func (s *Store) TouchThread(ctx context.Context, tx domain.Tx, id uuid.UUID, at time.Time) error {
	return mapErr(s.Q(tx).TouchAssistantThread(ctx, sqlc.TouchAssistantThreadParams{ID: id, UpdatedAt: at}))
}

// RenameThread implements assistant.Repo.
func (s *Store) RenameThread(ctx context.Context, tx domain.Tx, id, staffID uuid.UUID, title string, at time.Time) error {
	n, err := s.Q(tx).RenameAssistantThread(ctx, sqlc.RenameAssistantThreadParams{ID: id, StaffID: staffID, Title: title, UpdatedAt: at})
	if err == nil && n == 0 {
		return domain.ErrNotFound
	}
	return mapErr(err)
}

// DeleteThread implements assistant.Repo.
func (s *Store) DeleteThread(ctx context.Context, tx domain.Tx, id, staffID uuid.UUID) error {
	n, err := s.Q(tx).DeleteAssistantThread(ctx, sqlc.DeleteAssistantThreadParams{ID: id, StaffID: staffID})
	if err == nil && n == 0 {
		return domain.ErrNotFound
	}
	return mapErr(err)
}

// InsertMessage implements assistant.Repo.
func (s *Store) InsertMessage(ctx context.Context, tx domain.Tx, threadID uuid.UUID, m assistant.Message) error {
	src := make([]sourceJSON, len(m.Sources))
	for i, x := range m.Sources {
		src[i] = sourceJSON{Kind: x.Kind, ID: x.ID, Label: x.Label, Sub: x.Sub}
	}
	srcJSON, err := json.Marshal(src)
	if err != nil {
		return err
	}
	comps := m.Components
	if comps == nil {
		comps = []assistant.Component{}
	}
	compJSON, err := json.Marshal(comps)
	if err != nil {
		return err
	}
	return mapErr(s.Q(tx).InsertAssistantMessage(ctx, sqlc.InsertAssistantMessageParams{
		ID: m.ID, ThreadID: threadID, Role: m.Role, Text: m.Text, Sources: srcJSON, Components: compJSON, At: m.At,
	}))
}

// ---------------------------------------------------------------- retrieval (assistant.Records)

func toAssistantPatient(p sqlc.Patient, department string) assistant.Patient {
	out := assistant.Patient{
		ID: p.ID, MRN: p.Mrn, FirstName: p.FirstName, LastName: p.LastName, Sex: p.Sex, BloodType: p.BloodType,
		DOB: p.Dob, Allergies: p.Allergies, DepartmentID: p.DepartmentID, Department: department, Ward: p.Ward,
		Status: p.Status, Reason: p.Reason, DiagnosisCode: p.DiagnosisCode, Diagnosis: p.DiagnosisLabel, AdmittedAt: p.AdmittedAt,
	}
	if p.Bed != nil {
		out.Bed = *p.Bed
	}
	return out
}

// likeEscape escapes LIKE wildcards so a search term matches literally.
var likeEscape = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// FindPatients implements assistant.Records: MRN or national id exact, or a first or last name prefix.
func (s *Store) FindPatients(ctx context.Context, query string, limit int) ([]assistant.Patient, error) {
	query = strings.TrimSpace(query)
	rows, err := s.Q(nil).AssistantSearchPatients(ctx, sqlc.AssistantSearchPatientsParams{
		Exact: query, Prefix: likeEscape.Replace(strings.ToLower(query)), RowLimit: int32(limit),
	})
	out := make([]assistant.Patient, len(rows))
	for i, r := range rows {
		out[i] = toAssistantPatient(r.Patient, r.DepartmentName)
	}
	return out, mapErr(err)
}

// PatientSummary implements assistant.Records.
func (s *Store) PatientSummary(ctx context.Context, id uuid.UUID) (assistant.Patient, error) {
	r, err := s.Q(nil).AssistantGetPatient(ctx, id)
	if err != nil {
		return assistant.Patient{}, mapErr(err)
	}
	return toAssistantPatient(r.Patient, r.DepartmentName), nil
}

// PatientVitals implements assistant.Records.
func (s *Store) PatientVitals(ctx context.Context, patientID uuid.UUID, limit int) ([]assistant.Vital, error) {
	rows, err := s.Q(nil).AssistantListVitals(ctx, sqlc.AssistantListVitalsParams{PatientID: patientID, RowLimit: int32(limit)})
	out := make([]assistant.Vital, len(rows))
	for i, v := range rows {
		out[i] = assistant.Vital{Label: v.Label, Value: v.Value, Unit: v.Unit, Range: v.Range, State: v.State, TakenAt: v.TakenAt}
	}
	return out, mapErr(err)
}

// PatientMedications implements assistant.Records.
func (s *Store) PatientMedications(ctx context.Context, patientID uuid.UUID) ([]assistant.Medication, error) {
	rows, err := s.Q(nil).AssistantListMedications(ctx, patientID)
	out := make([]assistant.Medication, len(rows))
	for i, m := range rows {
		out[i] = assistant.Medication{Name: m.Name, Dose: m.Dose, Frequency: m.Frequency, PrescribedBy: m.PrescribedBy, Since: m.Since}
	}
	return out, mapErr(err)
}

// PatientsInStatus implements assistant.Records.
func (s *Store) PatientsInStatus(ctx context.Context, status string, departmentID *string, limit int) ([]assistant.Patient, error) {
	rows, err := s.Q(nil).AssistantListPatientsByStatus(ctx, sqlc.AssistantListPatientsByStatusParams{
		Status: status, DepartmentID: departmentID, RowLimit: int32(limit),
	})
	out := make([]assistant.Patient, len(rows))
	for i, r := range rows {
		out[i] = toAssistantPatient(r.Patient, r.DepartmentName)
	}
	return out, mapErr(err)
}

// Census implements assistant.Records.
func (s *Store) Census(ctx context.Context) ([]assistant.CensusRow, error) {
	rows, err := s.Q(nil).AssistantCensus(ctx)
	out := make([]assistant.CensusRow, len(rows))
	for i, r := range rows {
		out[i] = assistant.CensusRow{DepartmentID: r.DepartmentID, Department: r.DepartmentName, Status: r.Status, Patients: int(r.Patients)}
	}
	return out, mapErr(err)
}
