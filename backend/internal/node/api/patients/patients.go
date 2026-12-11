// Package patients serves the patient list, admission, import, the patient
// and the department columns. Handlers decode, call the domain and map.
package patients

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/api/gen"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/patients"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Patients implements the patients part of gen.StrictServerInterface.
type Patients struct {
	svc *patients.Service
}

// New returns the patients handlers.
func New(svc *patients.Service) *Patients { return &Patients{svc: svc} }

// ListPatients implements gen.StrictServerInterface.
func (h *Patients) ListPatients(ctx context.Context, req gen.ListPatientsRequestObject) (gen.ListPatientsResponseObject, error) {
	p := req.Params
	f, err := filter(req.Dept, p.Tab, p.Status, p.Ward, p.Attending, p.Q)
	if err != nil {
		return nil, err
	}
	q := patients.ListQuery{Filter: f}
	if p.Page != nil {
		q.Page = *p.Page
	}
	if p.PageSize != nil {
		q.PageSize = *p.PageSize
	}
	if p.Sort != nil {
		q.Sort = string(*p.Sort)
	}
	q.Desc = p.Dir != nil && *p.Dir == "desc"
	page, err := h.svc.List(ctx, q)
	if err != nil {
		return nil, err
	}
	out := gen.ListPatients200JSONResponse{Total: page.Total, Counts: page.Counts, Wards: page.Wards, Rows: make([]gen.PatientSummary, len(page.Rows))}
	for i, r := range page.Rows {
		out.Rows[i] = ToSummary(r)
	}
	for _, a := range page.Attendings {
		out.Attendings = append(out.Attendings, struct {
			Id   string `json:"id"`
			Name string `json:"name"`
		}{a.ID.String(), a.Name})
	}
	if out.Wards == nil {
		out.Wards = []string{}
	}
	if out.Attendings == nil {
		out.Attendings = []struct {
			Id   string `json:"id"`
			Name string `json:"name"`
		}{}
	}
	return out, nil
}

// ExportPatients implements gen.StrictServerInterface: the filtered list as
// CSV with the department's custom columns.
func (h *Patients) ExportPatients(ctx context.Context, req gen.ExportPatientsRequestObject) (gen.ExportPatientsResponseObject, error) {
	p := req.Params
	f, err := filter(req.Dept, p.Tab, p.Status, p.Ward, p.Attending, p.Q)
	if err != nil {
		return nil, err
	}
	ex, err := h.svc.Export(ctx, f)
	if err != nil {
		return nil, err
	}
	names := map[uuid.UUID]string{}
	for _, s := range ex.Staff {
		names[s.ID] = s.Name
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	head := []string{"MRN", "First name", "Last name", "Sex", "Date of birth", "Blood", "Ward", "Bed", "Attending", "Status", "Allergies", "Reason"}
	var custom []patients.Column
	for _, c := range ex.Columns {
		if !c.BuiltIn {
			custom = append(custom, c)
			head = append(head, c.Label)
		}
	}
	_ = w.Write(safeCells(head))
	for _, r := range ex.Rows {
		att := ""
		if r.AttendingID != nil {
			att = names[*r.AttendingID]
		}
		row := []string{r.MRN, r.FirstName, r.LastName, r.Sex, r.DOB.Format(time.DateOnly), r.BloodType, r.Ward, deref(r.Bed), att, r.Status,
			strings.Join(r.Allergies, "; "), r.Reason}
		for _, c := range custom {
			v := r.Custom[c.Key]
			if v == nil {
				row = append(row, "")
			} else {
				row = append(row, fmt.Sprint(v))
			}
		}
		_ = w.Write(safeCells(row))
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return gen.ExportPatients200TextcsvResponse{Body: &buf, ContentLength: int64(buf.Len())}, nil
}

// CreatePatient implements gen.StrictServerInterface.
func (h *Patients) CreatePatient(ctx context.Context, req gen.CreatePatientRequestObject) (gen.CreatePatientResponseObject, error) {
	r, err := h.svc.Admit(ctx, toNew(*req.Body))
	if err != nil {
		return nil, err
	}
	return gen.CreatePatient201JSONResponse(ToPatient(r)), nil
}

// ImportPatients implements gen.StrictServerInterface.
func (h *Patients) ImportPatients(ctx context.Context, req gen.ImportPatientsRequestObject) (gen.ImportPatientsResponseObject, error) {
	rows := make([]patients.NewPatient, len(*req.Body))
	for i, n := range *req.Body {
		rows[i] = toNew(n)
	}
	list, err := h.svc.Import(ctx, rows)
	if err != nil {
		return nil, err
	}
	out := make(gen.ImportPatients201JSONResponse, len(list))
	for i, p := range list {
		out[i] = ToSummary(p)
	}
	return out, nil
}

// GetPatient implements gen.StrictServerInterface; the read is audited.
func (h *Patients) GetPatient(ctx context.Context, req gen.GetPatientRequestObject) (gen.GetPatientResponseObject, error) {
	id, err := ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	r, err := h.svc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return gen.GetPatient200JSONResponse(ToPatient(r)), nil
}

// UpdatePatient implements gen.StrictServerInterface.
func (h *Patients) UpdatePatient(ctx context.Context, req gen.UpdatePatientRequestObject) (gen.UpdatePatientResponseObject, error) {
	id, err := ParseID(req.Id)
	if err != nil {
		return nil, err
	}
	b := req.Body
	p := patients.PatientPatch{Ward: b.Ward, BloodType: b.BloodType, AttendingID: b.AttendingId, Reason: b.Reason, CNAS: b.Cnas,
		Allergies: b.Allergies, Bed: b.Bed, BedSet: b.Bed != nil}
	if b.Status != nil {
		st := string(*b.Status)
		p.Status = &st
	}
	if b.Custom != nil {
		p.Custom = fromCustom(*b.Custom)
	}
	r, err := h.svc.Update(ctx, id, req.Params.IfMatch, p)
	if err != nil {
		return nil, err
	}
	return gen.UpdatePatient200JSONResponse(ToPatient(r)), nil
}

// ListColumns implements gen.StrictServerInterface.
func (h *Patients) ListColumns(ctx context.Context, req gen.ListColumnsRequestObject) (gen.ListColumnsResponseObject, error) {
	cols, err := h.svc.Columns(ctx, req.Dept)
	if err != nil {
		return nil, err
	}
	out := make(gen.ListColumns200JSONResponse, len(cols))
	for i, c := range cols {
		out[i] = toColumn(c)
	}
	return out, nil
}

// AddColumn implements gen.StrictServerInterface.
func (h *Patients) AddColumn(ctx context.Context, req gen.AddColumnRequestObject) (gen.AddColumnResponseObject, error) {
	b := req.Body
	in := patients.NewColumn{Label: b.Label, Type: string(b.Type), Format: b.Format, Required: b.Required != nil && *b.Required, Shared: b.Shared != nil && *b.Shared}
	if b.Options != nil {
		in.Options = *b.Options
	}
	c, err := h.svc.AddColumn(ctx, req.Dept, in)
	if err != nil {
		return nil, err
	}
	return gen.AddColumn201JSONResponse(toColumn(c)), nil
}

// UpdateColumn implements gen.StrictServerInterface.
func (h *Patients) UpdateColumn(ctx context.Context, req gen.UpdateColumnRequestObject) (gen.UpdateColumnResponseObject, error) {
	b := req.Body
	c, err := h.svc.UpdateColumn(ctx, req.Dept, req.Key, patients.ColumnPatch{
		Label: b.Label, Visible: b.Visible, Required: b.Required, Shared: b.Shared, Position: b.Position,
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateColumn200JSONResponse(toColumn(c)), nil
}

// RemoveColumn implements gen.StrictServerInterface.
func (h *Patients) RemoveColumn(ctx context.Context, req gen.RemoveColumnRequestObject) (gen.RemoveColumnResponseObject, error) {
	if err := h.svc.RemoveColumn(ctx, req.Dept, req.Key); err != nil {
		return nil, err
	}
	return gen.RemoveColumn204Response{}, nil
}

// ParseID reads a path id; a malformed id cannot name a row, so it is not found.
func ParseID(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, domain.ErrNotFound
	}
	return id, nil
}

func filter(dept string, tab *gen.PatientTab, status, ward, attending, q *string) (patients.Filter, error) {
	f := patients.Filter{DepartmentID: dept, Ward: ward}
	if q != nil {
		f.Q = *q
	}
	switch {
	case tab != nil && *tab != gen.PatientTabAll:
		st := string(*tab)
		f.Status = &st
	case tab == nil && status != nil && *status != "" && *status != "all":
		f.Status = status
	}
	if f.Ward != nil && *f.Ward == "" {
		f.Ward = nil
	}
	if attending != nil && *attending != "" {
		id, err := uuid.Parse(*attending)
		if err != nil {
			return f, domain.Invalid("attending", "Unknown staff member")
		}
		f.Attending = &id
	}
	return f, nil
}

func toNew(n gen.NewPatient) patients.NewPatient {
	out := patients.NewPatient{
		FirstName: n.FirstName, LastName: n.LastName, Sex: string(n.Sex), DOB: n.Dob, BloodType: n.BloodType, Ward: n.Ward, Bed: n.Bed,
		AttendingID: n.AttendingId, Reason: n.Reason, Allergies: n.Allergies, CNAS: n.Cnas, DepartmentID: n.DepartmentId,
	}
	if n.Custom != nil {
		out.Custom = fromCustom(*n.Custom)
	}
	return out
}

func fromCustom(m map[string]*gen.CustomValue) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if v == nil {
			out[k] = nil
		} else {
			out[k] = *v
		}
	}
	return out
}

func toCustom(m map[string]any) map[string]*gen.CustomValue {
	out := make(map[string]*gen.CustomValue, len(m))
	for k, v := range m {
		if v == nil {
			out[k] = nil
			continue
		}
		val := gen.CustomValue(v)
		out[k] = &val
	}
	return out
}

func toColumn(c patients.Column) gen.Column {
	out := gen.Column{Id: c.Key, Label: c.Label, Type: gen.ColumnType(c.Type), BuiltIn: c.BuiltIn, Visible: c.Visible, Format: c.Format}
	out.Position, out.Required, out.Shared = &c.Position, &c.Required, &c.Share
	if c.Options != nil {
		out.Options = &c.Options
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func cnas(p patients.Patient) string {
	if s, ok := p.Custom["cnas"].(string); ok {
		return s
	}
	return ""
}

func attending(p patients.Patient) string {
	if p.AttendingID == nil {
		return ""
	}
	return p.AttendingID.String()
}

func sharedWith(p patients.Patient) []string {
	out := []string{}
	seen := map[uuid.UUID]bool{}
	for _, s := range p.Shares {
		if !seen[s.PeerID] {
			seen[s.PeerID] = true
			out = append(out, s.PeerID.String())
		}
	}
	return out
}

// ToSummary maps a patient to its list row.
func ToSummary(p patients.Patient) gen.PatientSummary {
	out := gen.PatientSummary{
		Id: p.ID.String(), Mrn: p.MRN, FirstName: p.FirstName, LastName: p.LastName, Sex: gen.PatientSummarySex(p.Sex),
		Dob: p.DOB.Format(time.DateOnly), BloodType: p.BloodType, DepartmentId: p.DepartmentID, Ward: p.Ward, Bed: p.Bed,
		AttendingId: attending(p), Status: gen.PatientStatus(p.Status), Allergies: nonNil(p.Allergies), Cnas: cnas(p), Phone: p.Phone,
		Wilaya: p.Wilaya, AdmittedAt: p.AdmittedAt, Reason: p.Reason, Custom: toCustom(p.Custom), SharedWith: sharedWith(p),
		UpdatedAt: p.UpdatedAt, Version: p.Version,
	}
	out.Diagnosis.Code, out.Diagnosis.Label = p.DiagnosisCode, p.DiagnosisLabel
	return out
}

// ToPatient maps a full record.
func ToPatient(r patients.Record) gen.Patient {
	p := r.Patient
	out := gen.Patient{
		Id: p.ID.String(), Mrn: p.MRN, FirstName: p.FirstName, LastName: p.LastName, Sex: gen.PatientSex(p.Sex),
		Dob: p.DOB.Format(time.DateOnly), BloodType: p.BloodType, DepartmentId: p.DepartmentID, Ward: p.Ward, Bed: p.Bed,
		AttendingId: attending(p), Status: gen.PatientStatus(p.Status), Allergies: nonNil(p.Allergies), Cnas: cnas(p), Phone: p.Phone,
		Wilaya: p.Wilaya, AdmittedAt: p.AdmittedAt, Reason: p.Reason, Custom: toCustom(p.Custom), SharedWith: sharedWith(p),
		UpdatedAt: p.UpdatedAt, Version: p.Version,
		RecordHtml: r.Live.HTML, RecordVersion: r.Live.Number, RecordSavedAt: r.Live.CreatedAt, RecordSigned: r.Live.Signed(),
		Vitals: []gen.Vital{}, Medications: []gen.Medication{}, Events: []gen.RecordEvent{}, Comments: []gen.RecordComment{},
		Versions: []gen.RecordVersion{}, Shares: []gen.RecordShare{},
	}
	out.Diagnosis.Code, out.Diagnosis.Label = p.DiagnosisCode, p.DiagnosisLabel
	for _, v := range r.Vitals {
		out.Vitals = append(out.Vitals, gen.Vital{Label: v.Label, Value: v.Value, Unit: v.Unit, Range: v.Range, State: gen.VitalState(v.State)})
	}
	for _, m := range r.Medications {
		out.Medications = append(out.Medications, ToMedication(m))
	}
	for _, e := range r.Events {
		out.Events = append(out.Events, gen.RecordEvent{Id: e.ID.String(), Kind: gen.RecordEventKind(e.Kind), Actor: e.Actor, Text: e.Text, Meta: e.Meta, At: e.At})
	}
	replies := map[uuid.UUID][]gen.CommentReply{}
	for i := len(r.Comments) - 1; i >= 0; i-- { // oldest reply first
		c := r.Comments[i]
		if c.ParentID != nil {
			replies[*c.ParentID] = append(replies[*c.ParentID], gen.CommentReply{Id: c.ID.String(), Author: c.AuthorName, Body: c.Body, At: c.At})
		}
	}
	for _, c := range r.Comments {
		if c.ParentID == nil {
			gc := ToComment(c)
			if rs := replies[c.ID]; rs != nil {
				gc.Replies = rs
			}
			out.Comments = append(out.Comments, gc)
		}
	}
	for i, v := range r.Versions {
		label := fmt.Sprintf("v%d", v.Number)
		if i == 0 {
			label += " · live"
		}
		out.Versions = append(out.Versions, ToVersion(v, label))
	}
	for _, s := range p.Shares {
		out.Shares = append(out.Shares, gen.RecordShare{Id: s.ID.String(), HospitalId: s.PeerID.String(), Purpose: s.Purpose, GrantedAt: s.GrantedAt, ExpiresAt: s.ExpiresAt})
	}
	return out
}

// ToVersion maps a record version.
func ToVersion(v patients.Version, label string) gen.RecordVersion {
	signed := v.Signed()
	return gen.RecordVersion{Id: v.ID.String(), Label: label, At: v.CreatedAt, Author: v.AuthorName, Summary: v.Summary, Signed: &signed}
}

// ToComment maps a comment without its replies.
func ToComment(c patients.Comment) gen.RecordComment {
	mentions := make([]string, len(c.Mentions))
	for i, m := range c.Mentions {
		mentions[i] = m.String()
	}
	resolved := c.Resolved
	return gen.RecordComment{Id: c.ID.String(), Author: c.AuthorName, Body: c.Body, Section: c.Section, At: c.At,
		Mentions: &mentions, Resolved: &resolved, Replies: []gen.CommentReply{}}
}

// ToMedication maps a medication; since is a date.
func ToMedication(m patients.Medication) gen.Medication {
	return gen.Medication{Name: m.Name, Dose: m.Dose, Frequency: m.Frequency, PrescribedBy: m.PrescribedBy, Since: m.Since.Format(time.DateOnly)}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// safeCells defuses spreadsheet formulas: a cell starting with =, +, -, @, tab
// or carriage return gets a leading quote so a spreadsheet shows it as text.
func safeCells(row []string) []string {
	for i, c := range row {
		if c != "" && strings.ContainsRune("=+-@\t\r", rune(c[0])) {
			row[i] = "'" + c
		}
	}
	return row
}
