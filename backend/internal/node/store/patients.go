package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/patients"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Department implements patients.Repo.
func (s *Store) Department(ctx context.Context, tx domain.Tx, id string) (patients.Department, error) {
	d, err := s.Q(tx).GetDepartment(ctx, id)
	return patients.Department{ID: d.ID, Name: d.Name, Head: d.Head}, mapErr(err)
}

// Self implements patients.Repo: the self peer, named by node_settings.node_id.
func (s *Store) Self(ctx context.Context, tx domain.Tx) (patients.Peer, error) {
	q := s.Q(tx)
	p, err := q.GetSelfPeer(ctx)
	if err != nil {
		return patients.Peer{}, mapErr(err)
	}
	ns, err := q.GetNodeSettings(ctx)
	if err != nil {
		return patients.Peer{}, mapErr(err)
	}
	return patients.Peer{ID: p.ID, Node: ns.NodeID, Name: p.Name, IsSelf: true}, nil
}

// Hospital implements patients.Repo.
func (s *Store) Hospital(ctx context.Context, tx domain.Tx, id uuid.UUID) (patients.Peer, error) {
	p, err := s.Q(tx).GetPeer(ctx, id)
	return patients.Peer{ID: p.ID, Node: p.NodeID, Name: p.Name, IsSelf: p.IsSelf}, mapErr(err)
}

// StaffDirectory implements patients.Repo.
func (s *Store) StaffDirectory(ctx context.Context, tx domain.Tx) ([]patients.Person, error) {
	rows, err := s.Q(tx).ListStaff(ctx)
	out := make([]patients.Person, len(rows))
	for i, r := range rows {
		out[i] = patients.Person{ID: r.Staff.ID, Name: r.Staff.Name}
	}
	return out, mapErr(err)
}

func toColumn(c sqlc.PatientColumn) patients.Column {
	return patients.Column{
		Key: c.Key, Label: c.Label, Type: c.Type, BuiltIn: c.BuiltIn, Visible: c.Visible, Required: c.Required,
		Share: c.ShareWithNetwork, Format: c.Format, Options: c.Options, Position: int(c.Position),
	}
}

// Columns implements patients.Repo.
func (s *Store) Columns(ctx context.Context, tx domain.Tx, dept string) ([]patients.Column, error) {
	rows, err := s.Q(tx).ListColumns(ctx, dept)
	out := make([]patients.Column, len(rows))
	for i, c := range rows {
		out[i] = toColumn(c)
	}
	return out, mapErr(err)
}

// Column implements patients.Repo.
func (s *Store) Column(ctx context.Context, tx domain.Tx, dept, key string) (patients.Column, error) {
	c, err := s.Q(tx).GetColumn(ctx, sqlc.GetColumnParams{DepartmentID: dept, Key: key})
	return toColumn(c), mapErr(err)
}

// ColumnKeyTaken implements patients.Repo.
func (s *Store) ColumnKeyTaken(ctx context.Context, tx domain.Tx, dept, key string) (bool, error) {
	ok, err := s.Q(tx).ColumnKeyTaken(ctx, sqlc.ColumnKeyTakenParams{DepartmentID: dept, Key: key})
	return ok, mapErr(err)
}

// NextColumnPosition implements patients.Repo.
func (s *Store) NextColumnPosition(ctx context.Context, tx domain.Tx, dept string) (int, error) {
	n, err := s.Q(tx).NextColumnPosition(ctx, dept)
	return int(n), mapErr(err)
}

// InsertColumn implements patients.Repo.
func (s *Store) InsertColumn(ctx context.Context, tx domain.Tx, dept string, c patients.Column, now time.Time) error {
	return mapErr(s.Q(tx).InsertColumn(ctx, sqlc.InsertColumnParams{
		DepartmentID: dept, Key: c.Key, Label: c.Label, Type: c.Type, BuiltIn: c.BuiltIn, Visible: c.Visible, Required: c.Required,
		ShareWithNetwork: c.Share, Format: c.Format, Options: c.Options, Position: int32(c.Position), CreatedAt: now,
	}))
}

// UpdateColumn implements patients.Repo.
func (s *Store) UpdateColumn(ctx context.Context, tx domain.Tx, dept string, c patients.Column) error {
	return mapErr(s.Q(tx).UpdateColumn(ctx, sqlc.UpdateColumnParams{
		DepartmentID: dept, Key: c.Key, Label: c.Label, Visible: c.Visible, Required: c.Required, ShareWithNetwork: c.Share, Position: int32(c.Position),
	}))
}

// DeleteColumn implements patients.Repo.
func (s *Store) DeleteColumn(ctx context.Context, tx domain.Tx, dept, key string) error {
	return mapErr(s.Q(tx).DeleteColumn(ctx, sqlc.DeleteColumnParams{DepartmentID: dept, Key: key}))
}

// AddCustomKey implements patients.Repo.
func (s *Store) AddCustomKey(ctx context.Context, tx domain.Tx, dept, key string) error {
	return mapErr(s.Q(tx).AddCustomKey(ctx, sqlc.AddCustomKeyParams{DepartmentID: dept, Key: key}))
}

// LockMRN implements patients.Repo.
func (s *Store) LockMRN(ctx context.Context, tx domain.Tx) error {
	return mapErr(s.Q(tx).LockMRN(ctx))
}

// NextMRNNumber implements patients.Repo.
func (s *Store) NextMRNNumber(ctx context.Context, tx domain.Tx, prefix string) (int, error) {
	n, err := s.Q(tx).NextMRNNumber(ctx, prefix)
	return int(n), mapErr(err)
}

func toPatient(p sqlc.Patient) (patients.Patient, error) {
	custom := map[string]any{}
	if len(p.Custom) > 0 {
		if err := json.Unmarshal(p.Custom, &custom); err != nil {
			return patients.Patient{}, err
		}
	}
	return patients.Patient{
		ID: p.ID, OriginPeerID: fromPgUUID(p.OriginPeerID), MRN: p.Mrn, FirstName: p.FirstName, LastName: p.LastName, Sex: p.Sex, DOB: p.Dob,
		BloodType: p.BloodType, Phone: p.Phone, Wilaya: p.Wilaya, Allergies: p.Allergies, DepartmentID: p.DepartmentID,
		Ward: p.Ward, Bed: p.Bed, AttendingID: fromPgUUID(p.AttendingID), Status: p.Status, AdmittedAt: p.AdmittedAt,
		DischargedAt: fromPgTime(p.DischargedAt), Reason: p.Reason, DiagnosisCode: p.DiagnosisCode, DiagnosisLabel: p.DiagnosisLabel,
		Custom: custom, Version: int(p.Version), UpdatedAt: p.UpdatedAt,
	}, nil
}

func customJSON(m map[string]any) ([]byte, error) {
	if m == nil {
		m = map[string]any{}
	}
	return json.Marshal(m)
}

// InsertPatient implements patients.Repo.
func (s *Store) InsertPatient(ctx context.Context, tx domain.Tx, p patients.Patient, now time.Time) error {
	custom, err := customJSON(p.Custom)
	if err != nil {
		return err
	}
	return mapErr(s.Q(tx).InsertPatient(ctx, sqlc.InsertPatientParams{
		ID: p.ID, OriginPeerID: pgUUID(p.OriginPeerID), Mrn: p.MRN, FirstName: p.FirstName, LastName: p.LastName, Sex: p.Sex, Dob: p.DOB,
		BloodType: p.BloodType, Phone: p.Phone, Wilaya: p.Wilaya, Allergies: p.Allergies, DepartmentID: p.DepartmentID, Ward: p.Ward,
		Bed: p.Bed, AttendingID: pgUUID(p.AttendingID), Status: p.Status, AdmittedAt: p.AdmittedAt, Reason: p.Reason,
		DiagnosisCode: p.DiagnosisCode, DiagnosisLabel: p.DiagnosisLabel, Custom: custom, CreatedAt: now, UpdatedAt: p.UpdatedAt,
	}))
}

// Patient implements patients.Repo.
func (s *Store) Patient(ctx context.Context, tx domain.Tx, id uuid.UUID) (patients.Patient, error) {
	p, err := s.Q(tx).GetPatient(ctx, id)
	if err != nil {
		return patients.Patient{}, mapErr(err)
	}
	return toPatient(p)
}

// PatientForUpdate implements patients.Repo.
func (s *Store) PatientForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (patients.Patient, error) {
	p, err := s.Q(tx).GetPatientForUpdate(ctx, id)
	if err != nil {
		return patients.Patient{}, mapErr(err)
	}
	return toPatient(p)
}

// UpdatePatient implements patients.Repo; false when version is stale.
func (s *Store) UpdatePatient(ctx context.Context, tx domain.Tx, p patients.Patient, version int, now time.Time) (bool, error) {
	custom, err := customJSON(p.Custom)
	if err != nil {
		return false, err
	}
	n, err := s.Q(tx).UpdatePatient(ctx, sqlc.UpdatePatientParams{
		ID: p.ID, Version: int64(version), Ward: p.Ward, Bed: p.Bed, Status: p.Status, BloodType: p.BloodType,
		AttendingID: pgUUID(p.AttendingID), Allergies: p.Allergies, Reason: p.Reason, Custom: custom,
		DischargedAt: pgTime(p.DischargedAt), UpdatedAt: now,
	})
	return n == 1, mapErr(err)
}

// TouchPatient implements patients.Repo.
func (s *Store) TouchPatient(ctx context.Context, tx domain.Tx, id uuid.UUID, now time.Time) error {
	return mapErr(s.Q(tx).TouchPatient(ctx, sqlc.TouchPatientParams{ID: id, UpdatedAt: now}))
}

// ListPatients implements patients.Repo.
func (s *Store) ListPatients(ctx context.Context, tx domain.Tx, f patients.Filter, sortKey string, asc bool, limit, offset int) ([]patients.Patient, error) {
	rows, err := s.Q(tx).ListPatients(ctx, sqlc.ListPatientsParams{
		DepartmentID: f.DepartmentID, Status: f.Status, Ward: f.Ward, Attending: pgUUID(f.Attending), Q: f.Q,
		Ascending: asc, SortKey: sortKey, RowLimit: int32(limit), RowOffset: int32(offset),
	})
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]patients.Patient, len(rows))
	for i, r := range rows {
		if out[i], err = toPatient(r.Patient); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// CountByStatus implements patients.Repo.
func (s *Store) CountByStatus(ctx context.Context, tx domain.Tx, f patients.Filter) (map[string]int, error) {
	rows, err := s.Q(tx).CountPatientsByStatus(ctx, sqlc.CountPatientsByStatusParams{
		DepartmentID: f.DepartmentID, Ward: f.Ward, Attending: pgUUID(f.Attending), Q: f.Q,
	})
	out := map[string]int{}
	for _, r := range rows {
		out[r.Status] = int(r.N)
	}
	return out, mapErr(err)
}

// Wards implements patients.Repo.
func (s *Store) Wards(ctx context.Context, tx domain.Tx, dept string) ([]string, error) {
	w, err := s.Q(tx).ListWards(ctx, dept)
	return w, mapErr(err)
}

// Attendings implements patients.Repo.
func (s *Store) Attendings(ctx context.Context, tx domain.Tx, dept string) ([]patients.Person, error) {
	rows, err := s.Q(tx).ListAttendings(ctx, dept)
	out := make([]patients.Person, len(rows))
	for i, r := range rows {
		out[i] = patients.Person{ID: r.ID, Name: r.Name}
	}
	return out, mapErr(err)
}

func toShare(sh sqlc.Share) patients.Share {
	return patients.Share{
		ID: sh.ID, PatientID: sh.PatientID, PeerID: sh.PeerID, Purpose: sh.Purpose, GrantedBy: fromPgUUID(sh.GrantedBy),
		GrantedAt: sh.GrantedAt, ExpiresAt: sh.ExpiresAt, RevokedAt: fromPgTime(sh.RevokedAt),
	}
}

// ActiveShares implements patients.Repo.
func (s *Store) ActiveShares(ctx context.Context, tx domain.Tx, ids []uuid.UUID, now time.Time) ([]patients.Share, error) {
	rows, err := s.Q(tx).ListActiveShares(ctx, sqlc.ListActiveSharesParams{PatientIds: ids, Now: now})
	out := make([]patients.Share, len(rows))
	for i, r := range rows {
		out[i] = toShare(r)
	}
	return out, mapErr(err)
}

func toVersion(v sqlc.RecordVersion) patients.Version {
	return patients.Version{
		ID: v.ID, Number: int(v.Number), HTML: v.Html, Summary: v.Summary, AuthorID: fromPgUUID(v.AuthorID), AuthorName: v.AuthorName,
		SignedByID: fromPgUUID(v.SignedByID), SignedAt: fromPgTime(v.SignedAt), RestoredFrom: fromPgUUID(v.RestoredFrom), CreatedAt: v.CreatedAt,
		RowVersion: v.Version,
	}
}

// Versions implements patients.Repo.
func (s *Store) Versions(ctx context.Context, tx domain.Tx, pid uuid.UUID) ([]patients.Version, error) {
	rows, err := s.Q(tx).ListRecordVersions(ctx, pid)
	out := make([]patients.Version, len(rows))
	for i, r := range rows {
		out[i] = toVersion(r)
	}
	return out, mapErr(err)
}

// LiveVersion implements patients.Repo.
func (s *Store) LiveVersion(ctx context.Context, tx domain.Tx, pid uuid.UUID) (patients.Version, error) {
	v, err := s.Q(tx).GetLiveVersion(ctx, pid)
	return toVersion(v), mapErr(err)
}

// Version implements patients.Repo.
func (s *Store) Version(ctx context.Context, tx domain.Tx, id, pid uuid.UUID) (patients.Version, error) {
	v, err := s.Q(tx).GetRecordVersion(ctx, sqlc.GetRecordVersionParams{ID: id, PatientID: pid})
	return toVersion(v), mapErr(err)
}

// InsertVersion implements patients.Repo.
func (s *Store) InsertVersion(ctx context.Context, tx domain.Tx, p patients.Patient, v patients.Version) error {
	return mapErr(s.Q(tx).InsertRecordVersion(ctx, sqlc.InsertRecordVersionParams{
		ID: v.ID, PatientID: p.ID, OriginPeerID: pgUUID(p.OriginPeerID), Number: int32(v.Number), Html: v.HTML, Summary: v.Summary,
		AuthorID: pgUUID(v.AuthorID), AuthorName: v.AuthorName, RestoredFrom: pgUUID(v.RestoredFrom), CreatedAt: v.CreatedAt,
	}))
}

// SignVersion implements patients.Repo; false when the row version is stale.
func (s *Store) SignVersion(ctx context.Context, tx domain.Tx, v patients.Version, by uuid.UUID, now time.Time) (bool, error) {
	n, err := s.Q(tx).SignRecordVersion(ctx, sqlc.SignRecordVersionParams{
		ID: v.ID, SignedByID: pgUUID(&by), SignedAt: at(now), Version: v.RowVersion,
	})
	return n == 1, mapErr(err)
}

// Events implements patients.Repo.
func (s *Store) Events(ctx context.Context, tx domain.Tx, pid uuid.UUID) ([]patients.Event, error) {
	rows, err := s.Q(tx).ListRecordEvents(ctx, pid)
	out := make([]patients.Event, len(rows))
	for i, e := range rows {
		out[i] = patients.Event{ID: e.ID, Kind: e.Kind, Actor: e.ActorName, Text: e.Text, Meta: e.Meta, At: e.At}
	}
	return out, mapErr(err)
}

// InsertEvent implements patients.Repo.
func (s *Store) InsertEvent(ctx context.Context, tx domain.Tx, pid uuid.UUID, e patients.Event) error {
	return mapErr(s.Q(tx).InsertRecordEvent(ctx, sqlc.InsertRecordEventParams{
		ID: e.ID, PatientID: pid, Kind: e.Kind, ActorName: e.Actor, Text: e.Text, Meta: e.Meta, At: e.At,
	}))
}

func toComment(c sqlc.Comment) patients.Comment {
	return patients.Comment{
		ID: c.ID, ParentID: fromPgUUID(c.ParentID), Section: c.Section, AuthorID: fromPgUUID(c.AuthorID), AuthorName: c.AuthorName,
		Body: c.Body, Mentions: c.Mentions, Resolved: c.Resolved, At: c.At,
	}
}

// Comments implements patients.Repo.
func (s *Store) Comments(ctx context.Context, tx domain.Tx, pid uuid.UUID) ([]patients.Comment, error) {
	rows, err := s.Q(tx).ListComments(ctx, pid)
	out := make([]patients.Comment, len(rows))
	for i, c := range rows {
		out[i] = toComment(c)
	}
	return out, mapErr(err)
}

// Comment implements patients.Repo.
func (s *Store) Comment(ctx context.Context, tx domain.Tx, id, pid uuid.UUID) (patients.Comment, error) {
	c, err := s.Q(tx).GetComment(ctx, sqlc.GetCommentParams{ID: id, PatientID: pid})
	return toComment(c), mapErr(err)
}

// InsertComment implements patients.Repo.
func (s *Store) InsertComment(ctx context.Context, tx domain.Tx, pid uuid.UUID, c patients.Comment) error {
	mentions := c.Mentions
	if mentions == nil {
		mentions = []uuid.UUID{}
	}
	return mapErr(s.Q(tx).InsertComment(ctx, sqlc.InsertCommentParams{
		ID: c.ID, PatientID: pid, ParentID: pgUUID(c.ParentID), Section: c.Section, AuthorID: pgUUID(c.AuthorID),
		AuthorName: c.AuthorName, Body: c.Body, Mentions: mentions, At: c.At,
	}))
}

// SetCommentResolved implements patients.Repo.
func (s *Store) SetCommentResolved(ctx context.Context, tx domain.Tx, id uuid.UUID, resolved bool) error {
	return mapErr(s.Q(tx).SetCommentResolved(ctx, sqlc.SetCommentResolvedParams{ID: id, Resolved: resolved}))
}

// LatestVitals implements patients.Repo.
func (s *Store) LatestVitals(ctx context.Context, tx domain.Tx, pid uuid.UUID) ([]patients.Vital, error) {
	rows, err := s.Q(tx).ListLatestVitals(ctx, pid)
	out := make([]patients.Vital, len(rows))
	for i, v := range rows {
		out[i] = patients.Vital{Label: v.Label, Value: v.Value, Unit: v.Unit, Range: v.Range, State: v.State, TakenAt: v.TakenAt, TakenBy: fromPgUUID(v.TakenBy)}
	}
	return out, mapErr(err)
}

// InsertVital implements patients.Repo.
func (s *Store) InsertVital(ctx context.Context, tx domain.Tx, id, pid uuid.UUID, v patients.Vital) error {
	return mapErr(s.Q(tx).InsertVital(ctx, sqlc.InsertVitalParams{
		ID: id, PatientID: pid, Label: v.Label, Value: v.Value, Unit: v.Unit, Range: v.Range, State: v.State, TakenAt: v.TakenAt, TakenBy: pgUUID(v.TakenBy),
	}))
}

func toMedication(m sqlc.Medication) patients.Medication {
	return patients.Medication{ID: m.ID, Name: m.Name, Dose: m.Dose, Frequency: m.Frequency, PrescribedBy: m.PrescribedBy, Since: m.Since}
}

// ActiveMedications implements patients.Repo.
func (s *Store) ActiveMedications(ctx context.Context, tx domain.Tx, pid uuid.UUID) ([]patients.Medication, error) {
	rows, err := s.Q(tx).ListActiveMedications(ctx, pid)
	out := make([]patients.Medication, len(rows))
	for i, m := range rows {
		out[i] = toMedication(m)
	}
	return out, mapErr(err)
}

// ActiveMedicationByName implements patients.Repo.
func (s *Store) ActiveMedicationByName(ctx context.Context, tx domain.Tx, pid uuid.UUID, name string) (patients.Medication, error) {
	m, err := s.Q(tx).ActiveMedicationByName(ctx, sqlc.ActiveMedicationByNameParams{PatientID: pid, Name: name})
	return toMedication(m), mapErr(err)
}

// StopMedication implements patients.Repo.
func (s *Store) StopMedication(ctx context.Context, tx domain.Tx, id uuid.UUID, now time.Time) error {
	return mapErr(s.Q(tx).StopMedication(ctx, sqlc.StopMedicationParams{ID: id, StoppedAt: at(now)}))
}

// InsertMedication implements patients.Repo.
func (s *Store) InsertMedication(ctx context.Context, tx domain.Tx, pid uuid.UUID, m patients.Medication) error {
	return mapErr(s.Q(tx).InsertMedication(ctx, sqlc.InsertMedicationParams{
		ID: m.ID, PatientID: pid, Name: m.Name, Dose: m.Dose, Frequency: m.Frequency, PrescribedBy: m.PrescribedBy, Since: m.Since,
	}))
}

func toFile(f sqlc.File) patients.File {
	return patients.File{
		ID: f.ID, PatientID: f.PatientID, Name: f.Name, Mime: f.Mime, Size: f.Size, SHA256: f.Sha256, Path: f.Path,
		UploadedBy: fromPgUUID(f.UploadedBy), UploadedAt: f.UploadedAt,
	}
}

// Files implements patients.Repo.
func (s *Store) Files(ctx context.Context, tx domain.Tx, pid uuid.UUID) ([]patients.File, error) {
	rows, err := s.Q(tx).ListFiles(ctx, pid)
	out := make([]patients.File, len(rows))
	for i, f := range rows {
		out[i] = toFile(f)
	}
	return out, mapErr(err)
}

// File implements patients.Repo.
func (s *Store) File(ctx context.Context, tx domain.Tx, id uuid.UUID) (patients.File, error) {
	f, err := s.Q(tx).GetFile(ctx, id)
	return toFile(f), mapErr(err)
}

// InsertFile implements patients.Repo.
func (s *Store) InsertFile(ctx context.Context, tx domain.Tx, f patients.File) error {
	return mapErr(s.Q(tx).InsertFile(ctx, sqlc.InsertFileParams{
		ID: f.ID, PatientID: f.PatientID, Name: f.Name, Mime: f.Mime, Size: f.Size, Sha256: f.SHA256, Path: f.Path,
		UploadedBy: pgUUID(f.UploadedBy), UploadedAt: f.UploadedAt,
	}))
}

// Share implements patients.Repo.
func (s *Store) Share(ctx context.Context, tx domain.Tx, id, pid uuid.UUID) (patients.Share, error) {
	sh, err := s.Q(tx).GetShare(ctx, sqlc.GetShareParams{ID: id, PatientID: pid})
	return toShare(sh), mapErr(err)
}

// InsertShare implements patients.Repo.
func (s *Store) InsertShare(ctx context.Context, tx domain.Tx, sh patients.Share) error {
	return mapErr(s.Q(tx).InsertShare(ctx, sqlc.InsertShareParams{
		ID: sh.ID, PatientID: sh.PatientID, PeerID: sh.PeerID, Purpose: sh.Purpose, GrantedBy: pgUUID(sh.GrantedBy),
		GrantedAt: sh.GrantedAt, ExpiresAt: sh.ExpiresAt,
	}))
}

// RevokeShare implements patients.Repo.
func (s *Store) RevokeShare(ctx context.Context, tx domain.Tx, id uuid.UUID, now time.Time) error {
	return mapErr(s.Q(tx).RevokeShare(ctx, sqlc.RevokeShareParams{ID: id, RevokedAt: at(now)}))
}

// InsertNotification implements patients.Repo.
func (s *Store) InsertNotification(ctx context.Context, tx domain.Tx, n patients.Notification) error {
	var href *string
	if n.Href != "" {
		href = &n.Href
	}
	return mapErr(s.Q(tx).InsertNotification(ctx, sqlc.InsertNotificationParams{
		ID: n.ID, StaffID: pgUUID(n.StaffID), Kind: n.Kind, Title: n.Title, Body: n.Body, Href: href, At: n.At,
	}))
}

// InsertOutbox implements patients.Repo.
func (s *Store) InsertOutbox(ctx context.Context, tx domain.Tx, e patients.OutboxEvent) error {
	return mapErr(s.Q(tx).InsertOutbox(ctx, sqlc.InsertOutboxParams{
		EventID: e.ID, Aggregate: e.Aggregate, AggregateID: e.AggregateID, Version: int32(e.Version), Hlc: e.HLC, Type: e.Type,
		SchemaVersion: int32(e.SchemaVersion), Data: e.Data, ToPeerIds: e.ToPeers, CreatedAt: e.At,
	}))
}
