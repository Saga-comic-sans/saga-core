package patients

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Share expiry (D-24): 7 days by default, 30 at most.
const (
	DefaultShareTTL = 7 * 24 * time.Hour
	MaxShareTTL     = 30 * 24 * time.Hour
)

// Get returns the full record and writes a "read" audit row naming the patient.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Record, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Record{}, err
	}
	var r Record
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if r, err = s.record(ctx, tx, id); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, patientEntry(a, s.clock.Now(), "read", r.Name()+" · record", r.Patient))
	})
	return r, err
}

// record loads a patient with its record, without auditing.
func (s *Service) record(ctx context.Context, tx domain.Tx, id uuid.UUID) (Record, error) {
	p, err := s.repo.Patient(ctx, tx, id)
	if err != nil {
		return Record{}, err
	}
	ps := []Patient{p}
	if err := s.withShares(ctx, tx, ps); err != nil {
		return Record{}, err
	}
	r := Record{Patient: ps[0]}
	steps := []func() error{
		func() (err error) { r.Versions, err = s.repo.Versions(ctx, tx, id); return err },
		func() (err error) { r.Events, err = s.repo.Events(ctx, tx, id); return err },
		func() (err error) { r.Comments, err = s.repo.Comments(ctx, tx, id); return err },
		func() (err error) { r.Vitals, err = s.repo.LatestVitals(ctx, tx, id); return err },
		func() (err error) { r.Medications, err = s.repo.ActiveMedications(ctx, tx, id); return err },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return Record{}, err
		}
	}
	if len(r.Versions) > 0 {
		r.Live = r.Versions[0]
	}
	return r, nil
}

// Saved is the outcome of a record save or restore.
type Saved struct {
	At      time.Time
	Version int
}

// SaveRecord stores html (sanitised) as a new live version. It is a conflict
// when base is not the live number or the live version is signed.
func (s *Service) SaveRecord(ctx context.Context, id uuid.UUID, base int, html string) (Saved, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Saved{}, err
	}
	clean := Sanitize(html)
	now := s.clock.Now()
	var out Saved
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, live, self, err := s.liveForWrite(ctx, tx, id)
		if err != nil {
			return err
		}
		if base != live.Number || live.Signed() {
			return domain.ErrConflict
		}
		v := Version{ID: s.ids.New(), Number: live.Number + 1, HTML: clean, Summary: "Edited the record", AuthorID: &a.StaffID, AuthorName: a.Name, CreatedAt: now}
		if err := s.newVersion(ctx, tx, p, v, Event{Text: "edited the medical record", Meta: ptr("Saved on " + self.Node)}, a); err != nil {
			return err
		}
		out = Saved{At: now, Version: v.Number}
		return s.audit.Record(ctx, tx, patientEntry(a, now, "edited", p.Name()+" · medical record", p))
	})
	return out, err
}

// SignRecord signs and locks the live version; signing twice is a conflict.
func (s *Service) SignRecord(ctx context.Context, id uuid.UUID) (Version, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Version{}, err
	}
	now := s.clock.Now()
	var live Version
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		var p Patient
		if p, live, _, err = s.liveForWrite(ctx, tx, id); err != nil {
			return err
		}
		if live.Signed() {
			return domain.ErrConflict
		}
		ok, err := s.repo.SignVersion(ctx, tx, live, a.StaffID, now)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrConflict
		}
		live.SignedByID, live.SignedAt = &a.StaffID, &now
		e := Event{ID: s.ids.New(), Kind: "edit", Actor: a.Name, Text: fmt.Sprintf("signed v%d", live.Number), Meta: ptr("Locked"), At: now}
		if err := s.repo.InsertEvent(ctx, tx, p.ID, e); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, patientEntry(a, now, "signed", fmt.Sprintf("%s · record v%d", p.Name(), live.Number), p))
	})
	return live, err
}

// RestoreVersion copies an old version into a new live one; it works on a
// signed record too.
func (s *Service) RestoreVersion(ctx context.Context, id, versionID uuid.UUID) (Saved, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Saved{}, err
	}
	now := s.clock.Now()
	var out Saved
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, live, _, err := s.liveForWrite(ctx, tx, id)
		if err != nil {
			return err
		}
		old, err := s.repo.Version(ctx, tx, versionID, id)
		if err != nil {
			return err
		}
		v := Version{
			ID: s.ids.New(), Number: live.Number + 1, HTML: old.HTML, Summary: fmt.Sprintf("Restored v%d", old.Number),
			AuthorID: &a.StaffID, AuthorName: a.Name, RestoredFrom: &old.ID, CreatedAt: now,
		}
		if err := s.newVersion(ctx, tx, p, v, Event{Text: fmt.Sprintf("restored v%d", old.Number), Meta: ptr(fmt.Sprintf("as v%d", v.Number))}, a); err != nil {
			return err
		}
		out = Saved{At: now, Version: v.Number}
		return s.audit.Record(ctx, tx, patientEntry(a, now, "restored", fmt.Sprintf("%s · record v%d", p.Name(), old.Number), p))
	})
	return out, err
}

func (s *Service) liveForWrite(ctx context.Context, tx domain.Tx, id uuid.UUID) (Patient, Version, Peer, error) {
	p, err := s.writable(ctx, tx, id)
	if err != nil {
		return Patient{}, Version{}, Peer{}, err
	}
	self, err := s.repo.Self(ctx, tx)
	if err != nil {
		return Patient{}, Version{}, Peer{}, err
	}
	live, err := s.repo.LiveVersion(ctx, tx, id)
	if errors.Is(err, domain.ErrNotFound) {
		live, err = Version{}, nil // no version yet: base 0
	}
	return p, live, self, err
}

// newVersion inserts v, an edit event and touches the patient.
func (s *Service) newVersion(ctx context.Context, tx domain.Tx, p Patient, v Version, e Event, a domain.Actor) error {
	if err := s.repo.InsertVersion(ctx, tx, p, v); err != nil {
		return err
	}
	e.ID, e.Kind, e.Actor, e.At = s.ids.New(), "edit", a.Name, v.CreatedAt
	if err := s.repo.InsertEvent(ctx, tx, p.ID, e); err != nil {
		return err
	}
	return s.repo.TouchPatient(ctx, tx, p.ID, v.CreatedAt)
}

// Mentions returns the staff named "@Name" in body.
func Mentions(body string, staff []Person) []uuid.UUID {
	out := []uuid.UUID{}
	for _, p := range staff {
		if strings.Contains(body, "@"+p.Name) {
			out = append(out, p.ID)
		}
	}
	return out
}

// NewComment is a comment or, with ParentID, a reply.
type NewComment struct {
	Body, Section string
	ParentID      *uuid.UUID
}

// AddComment adds a comment; each @Name of a staff member is a mention and
// gets a notification.
func (s *Service) AddComment(ctx context.Context, id uuid.UUID, in NewComment) (Comment, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Comment{}, err
	}
	in.Body = strings.TrimSpace(in.Body)
	if in.Body == "" {
		return Comment{}, domain.Invalid("body", "Required")
	}
	if strings.TrimSpace(in.Section) == "" {
		in.Section = "Clinical notes"
	}
	staff, err := s.repo.StaffDirectory(ctx, nil)
	if err != nil {
		return Comment{}, err
	}
	now := s.clock.Now()
	c := Comment{ID: s.ids.New(), ParentID: in.ParentID, Section: in.Section, AuthorID: &a.StaffID, AuthorName: a.Name,
		Body: in.Body, Mentions: Mentions(in.Body, staff), At: now}
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.writable(ctx, tx, id)
		if err != nil {
			return err
		}
		if in.ParentID != nil {
			if _, err := s.repo.Comment(ctx, tx, *in.ParentID, id); errors.Is(err, domain.ErrNotFound) {
				return domain.Invalid("parentId", "Unknown comment")
			} else if err != nil {
				return err
			}
		}
		if err := s.repo.InsertComment(ctx, tx, id, c); err != nil {
			return err
		}
		e := Event{ID: s.ids.New(), Kind: "comment", Actor: a.Name, Text: "commented on " + c.Section, Meta: ptr(cut(c.Body, 60)), At: now}
		if err := s.repo.InsertEvent(ctx, tx, id, e); err != nil {
			return err
		}
		for _, m := range c.Mentions {
			n := Notification{ID: s.ids.New(), StaffID: &m, Kind: "record", Title: a.Name + " mentioned you on " + p.Name(),
				Body: cut(c.Body, 140), Href: "/patients/" + id.String(), At: now}
			if err := s.repo.InsertNotification(ctx, tx, n); err != nil {
				return err
			}
		}
		return s.audit.Record(ctx, tx, patientEntry(a, now, "commented on", p.Name()+" · "+c.Section, p))
	})
	return c, err
}

// ResolveComment resolves or reopens a comment.
func (s *Service) ResolveComment(ctx context.Context, id, commentID uuid.UUID, resolved bool) (Comment, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Comment{}, err
	}
	now := s.clock.Now()
	var c Comment
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.writable(ctx, tx, id)
		if err != nil {
			return err
		}
		if c, err = s.repo.Comment(ctx, tx, commentID, id); err != nil {
			return err
		}
		if err := s.repo.SetCommentResolved(ctx, tx, commentID, resolved); err != nil {
			return err
		}
		c.Resolved = resolved
		action := "resolved comment on"
		if !resolved {
			action = "reopened comment on"
		}
		return s.audit.Record(ctx, tx, patientEntry(a, now, action, p.Name()+" · "+c.Section, p))
	})
	return c, err
}

var vitalStates = map[string]bool{"normal": true, "watch": true, "critical": true}

// AddVital records a reading; a critical one notifies the attending (or the node) with an alert.
func (s *Service) AddVital(ctx context.Context, id uuid.UUID, v Vital) (Vital, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Vital{}, err
	}
	fields := map[string]string{}
	if strings.TrimSpace(v.Label) == "" {
		fields["label"] = "Required"
	}
	if strings.TrimSpace(v.Value) == "" {
		fields["value"] = "Required"
	}
	if !vitalStates[v.State] {
		fields["state"] = "Use normal, watch or critical"
	}
	if len(fields) > 0 {
		return Vital{}, &domain.ValidationError{Fields: fields}
	}
	now := s.clock.Now()
	v.TakenAt, v.TakenBy = now, &a.StaffID
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.writable(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.repo.InsertVital(ctx, tx, s.ids.New(), id, v); err != nil {
			return err
		}
		if v.State == "critical" {
			n := Notification{ID: s.ids.New(), StaffID: p.AttendingID, Kind: "alert",
				Title: strings.TrimSpace("Critical " + strings.ToLower(v.Label) + ": " + v.Value + " " + v.Unit),
				Body:  p.Name() + " · " + p.Ward, Href: "/patients/" + id.String(), At: now}
			if err := s.repo.InsertNotification(ctx, tx, n); err != nil {
				return err
			}
		}
		return s.audit.Record(ctx, tx, patientEntry(a, now, "recorded", p.Name()+" · "+v.Label, p))
	})
	return v, err
}

// AddMedication prescribes a drug. When the same drug is already active, the
// old row is stopped and the activity says "changed X from A to B".
func (s *Service) AddMedication(ctx context.Context, id uuid.UUID, m Medication, since string) (Medication, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Medication{}, err
	}
	m.Name, m.Dose, m.Frequency = strings.TrimSpace(m.Name), strings.TrimSpace(m.Dose), strings.TrimSpace(m.Frequency)
	fields := map[string]string{}
	for k, v := range map[string]string{"name": m.Name, "dose": m.Dose, "frequency": m.Frequency} {
		if v == "" {
			fields[k] = "Required"
		}
	}
	now := s.clock.Now()
	y, mo, d := now.Date()
	m.Since = time.Date(y, mo, d, 0, 0, 0, 0, time.UTC)
	if since = strings.TrimSpace(since); since != "" {
		if t, err := time.Parse(time.DateOnly, since); err == nil {
			m.Since = t
		} else {
			fields["since"] = "Use a date like 2026-12-02"
		}
	}
	if len(fields) > 0 {
		return Medication{}, &domain.ValidationError{Fields: fields}
	}
	if strings.TrimSpace(m.PrescribedBy) == "" {
		m.PrescribedBy = a.Name
	}
	m.ID = s.ids.New()
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.writable(ctx, tx, id)
		if err != nil {
			return err
		}
		text, action := "prescribed "+m.Name+" "+m.Dose, "prescribed"
		old, err := s.repo.ActiveMedicationByName(ctx, tx, id, m.Name)
		switch {
		case err == nil:
			if err := s.repo.StopMedication(ctx, tx, old.ID, now); err != nil {
				return err
			}
			text, action = "changed "+m.Name+" from "+old.Dose+" to "+m.Dose, "changed dose of"
		case !errors.Is(err, domain.ErrNotFound):
			return err
		}
		if err := s.repo.InsertMedication(ctx, tx, id, m); err != nil {
			return err
		}
		e := Event{ID: s.ids.New(), Kind: "edit", Actor: a.Name, Text: text, Meta: ptr("Current treatment"), At: now}
		if err := s.repo.InsertEvent(ctx, tx, id, e); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, patientEntry(a, now, action, p.Name()+" · "+m.Name, p))
	})
	return m, err
}

// Files lists a patient's attachments.
func (s *Service) Files(ctx context.Context, id uuid.UUID) ([]File, error) {
	if _, err := s.repo.Patient(ctx, nil, id); err != nil {
		return nil, err
	}
	return s.repo.Files(ctx, nil, id)
}

// Upload stores an attachment (at most MaxFileBytes) and records its sha256.
// The name is metadata only; the path on disk is the node's own.
func (s *Service) Upload(ctx context.Context, id uuid.UUID, name, mime string, r io.Reader) (File, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return File{}, err
	}
	if _, err := s.repo.Patient(ctx, nil, id); err != nil {
		return File{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "file"
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	path, size, sum, err := s.blobs.Save(ctx, r, MaxFileBytes)
	if err != nil {
		return File{}, err
	}
	now := s.clock.Now()
	f := File{ID: s.ids.New(), PatientID: id, Name: cut(name, 255), Mime: mime, Size: size, SHA256: sum, Path: path, UploadedBy: &a.StaffID, UploadedAt: now}
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.writable(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.repo.InsertFile(ctx, tx, f); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, patientEntry(a, now, "attached", p.Name()+" · "+f.Name, p))
	})
	if err != nil {
		return File{}, errors.Join(err, s.blobs.Remove(ctx, path))
	}
	return f, nil
}

// Download opens a file and writes a "read" audit row naming its patient.
func (s *Service) Download(ctx context.Context, fileID uuid.UUID) (File, io.ReadCloser, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return File{}, nil, err
	}
	f, err := s.repo.File(ctx, nil, fileID)
	if err != nil {
		return File{}, nil, err
	}
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.repo.Patient(ctx, tx, f.PatientID)
		if err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, patientEntry(a, s.clock.Now(), "read", p.Name()+" · "+f.Name, p))
	})
	if err != nil {
		return File{}, nil, err
	}
	rc, err := s.blobs.Open(ctx, f.Path)
	return f, rc, err
}

// ShareInput is the share dialog (D-24).
type ShareInput struct {
	HospitalID string
	Purpose    string
	ExpiresAt  *time.Time
}

// ShareRecord shares the record read-only with another hospital and queues
// share.granted for it, carrying only the shared fields.
func (s *Service) ShareRecord(ctx context.Context, id uuid.UUID, in ShareInput) (Record, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Record{}, err
	}
	now := s.clock.Now()
	fields := map[string]string{}
	if strings.TrimSpace(in.Purpose) == "" {
		fields["purpose"] = "Say why the record is shared"
	}
	exp := now.Add(DefaultShareTTL)
	if in.ExpiresAt != nil {
		exp = *in.ExpiresAt
		switch {
		case !exp.After(now):
			fields["expiresAt"] = "Pick a date in the future"
		case exp.After(now.Add(MaxShareTTL)):
			fields["expiresAt"] = "A share lasts 30 days at most"
		}
	}
	peerID, perr := uuid.Parse(in.HospitalID)
	if perr != nil {
		return Record{}, domain.ErrNotFound
	}
	if len(fields) > 0 {
		return Record{}, &domain.ValidationError{Fields: fields}
	}
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.writable(ctx, tx, id)
		if err != nil {
			return err
		}
		peer, err := s.repo.Hospital(ctx, tx, peerID)
		if err != nil {
			return err
		}
		if peer.IsSelf {
			return domain.Invalid("hospitalId", "This is your own hospital")
		}
		self, err := s.repo.Self(ctx, tx)
		if err != nil {
			return err
		}
		sh := Share{ID: s.ids.New(), PatientID: id, PeerID: peer.ID, Purpose: strings.TrimSpace(in.Purpose), GrantedBy: &a.StaffID, GrantedAt: now, ExpiresAt: exp}
		if err := s.repo.InsertShare(ctx, tx, sh); err != nil {
			return err
		}
		days := int(exp.Sub(now).Hours()+23) / 24
		e := Event{ID: s.ids.New(), Kind: "share", Actor: a.Name, Text: "Record shared read-only with " + peer.Name + " · " + sh.Purpose,
			Meta: ptr(fmt.Sprintf("Expires in %d days", days)), At: now}
		if err := s.repo.InsertEvent(ctx, tx, id, e); err != nil {
			return err
		}
		cols, err := s.repo.Columns(ctx, tx, p.DepartmentID)
		if err != nil {
			return err
		}
		data, err := json.Marshal(grantedData(self, p, sh, cols))
		if err != nil {
			return err
		}
		ev := OutboxEvent{ID: s.ids.New(), Aggregate: "share", AggregateID: sh.ID, Version: 1, HLC: hlc(now), Type: "share.granted",
			SchemaVersion: 1, Data: data, ToPeers: []uuid.UUID{peer.ID}, At: now}
		if err := s.repo.InsertOutbox(ctx, tx, ev); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, patientEntry(a, now, "shared", p.Name()+" with "+peer.Name+" (read-only)", p))
	})
	if err != nil {
		return Record{}, err
	}
	return s.record(ctx, nil, id)
}

// RevokeShare ends an active share and queues share.revoked.
func (s *Service) RevokeShare(ctx context.Context, id, shareID uuid.UUID) error {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	return s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		p, err := s.writable(ctx, tx, id)
		if err != nil {
			return err
		}
		sh, err := s.repo.Share(ctx, tx, shareID, id)
		if err != nil {
			return err
		}
		if sh.RevokedAt != nil {
			return domain.ErrNotFound
		}
		if err := s.repo.RevokeShare(ctx, tx, sh.ID, now); err != nil {
			return err
		}
		peer, err := s.repo.Hospital(ctx, tx, sh.PeerID)
		if err != nil {
			return err
		}
		self, err := s.repo.Self(ctx, tx)
		if err != nil {
			return err
		}
		e := Event{ID: s.ids.New(), Kind: "share", Actor: a.Name, Text: "Share with " + peer.Name + " revoked", At: now}
		if err := s.repo.InsertEvent(ctx, tx, id, e); err != nil {
			return err
		}
		data, err := json.Marshal(map[string]any{"origin": self.Node, "shareId": sh.ID, "patientId": p.ID, "revokedAt": now})
		if err != nil {
			return err
		}
		ev := OutboxEvent{ID: s.ids.New(), Aggregate: "share", AggregateID: sh.ID, Version: 2, HLC: hlc(now), Type: "share.revoked",
			SchemaVersion: 1, Data: data, ToPeers: []uuid.UUID{sh.PeerID}, At: now}
		if err := s.repo.InsertOutbox(ctx, tx, ev); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, patientEntry(a, now, "revoked share of", p.Name()+" with "+peer.Name, p))
	})
}

// grantedData is the share.granted payload: the built-ins that identify the
// patient and only the custom columns shared with the network.
func grantedData(self Peer, p Patient, sh Share, cols []Column) map[string]any {
	custom := map[string]any{}
	for _, c := range cols {
		if c.Share && !c.BuiltIn {
			custom[c.Key] = p.Custom[c.Key]
		}
	}
	return map[string]any{
		"origin": self.Node, "shareId": sh.ID, "mode": "read_only", "purpose": sh.Purpose, "grantedAt": sh.GrantedAt, "expiresAt": sh.ExpiresAt,
		"patient": map[string]any{
			"id": p.ID, "mrn": p.MRN, "firstName": p.FirstName, "lastName": p.LastName,
			"sex": p.Sex, "dob": p.DOB.Format(time.DateOnly), "custom": custom,
		},
	}
}

// hlc stamps an event.
// ponytail: physical milliseconds; swap for internal/platform/hlc once the hybrid clock is built.
func hlc(t time.Time) int64 { return t.UnixMilli() }

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
