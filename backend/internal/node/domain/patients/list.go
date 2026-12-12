package patients

import (
	"context"
	"errors"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

const (
	DefaultPageSize = 10
	MaxPageSize     = 100
	MaxImportRows   = 500
)

type ListQuery struct {
	Filter
	Page, PageSize int
	Sort           string
	Desc           bool
}

type Page struct {
	Rows       []Patient
	Total      int
	Counts     map[string]int
	Wards      []string
	Attendings []Person
}

var sortKeys = map[string]string{"name": "name", "mrn": "mrn", "age": "dob", "ward": "ward", "status": "status", "attending": "attending"}

func (s *Service) List(ctx context.Context, q ListQuery) (Page, error) {
	if _, err := s.repo.Department(ctx, nil, q.DepartmentID); err != nil {
		return Page{}, err
	}
	if q.Page == 0 {
		q.Page = 1
	}
	if q.PageSize == 0 {
		q.PageSize = DefaultPageSize
	}
	fields := map[string]string{}
	if q.Page < 1 {
		fields["page"] = "Use 1 or more"
	}
	if q.PageSize < 1 || q.PageSize > MaxPageSize {
		fields["pageSize"] = "Use 1 to 100"
	}
	if q.Status != nil && !slices.Contains(Statuses, *q.Status) {
		fields["tab"] = "Unknown tab"
	}
	key, ok := sortKeys[q.Sort]
	if !ok && q.Sort != "" {
		fields["sort"] = "Unknown sort"
	}
	if len(fields) > 0 {
		return Page{}, &domain.ValidationError{Fields: fields}
	}
	asc := !q.Desc
	switch {
	case key == "":
		key, asc = "updated", false
	case key == "dob":
		asc = !asc
	}
	q.Q = strings.TrimSpace(q.Q)

	rows, err := s.repo.ListPatients(ctx, nil, q.Filter, key, asc, q.PageSize, (q.Page-1)*q.PageSize)
	if err != nil {
		return Page{}, err
	}
	if err := s.withShares(ctx, nil, rows); err != nil {
		return Page{}, err
	}
	all := q.Filter
	all.Status = nil
	byStatus, err := s.repo.CountByStatus(ctx, nil, all)
	if err != nil {
		return Page{}, err
	}
	counts := map[string]int{"all": 0}
	for _, st := range Statuses {
		counts[st] = byStatus[st]
		counts["all"] += byStatus[st]
	}
	total := counts["all"]
	if q.Status != nil {
		total = counts[*q.Status]
	}
	wards, err := s.repo.Wards(ctx, nil, q.DepartmentID)
	if err != nil {
		return Page{}, err
	}
	att, err := s.repo.Attendings(ctx, nil, q.DepartmentID)
	if err != nil {
		return Page{}, err
	}
	return Page{Rows: rows, Total: total, Counts: counts, Wards: wards, Attendings: att}, nil
}

type Export struct {
	Rows    []Patient
	Columns []Column
	Staff   []Person
}

func (s *Service) Export(ctx context.Context, f Filter) (Export, error) {
	if _, err := s.repo.Department(ctx, nil, f.DepartmentID); err != nil {
		return Export{}, err
	}
	f.Q = strings.TrimSpace(f.Q)
	var (
		out Export
		err error
	)
	if out.Columns, err = s.repo.Columns(ctx, nil, f.DepartmentID); err != nil {
		return Export{}, err
	}
	if out.Staff, err = s.repo.StaffDirectory(ctx, nil); err != nil {
		return Export{}, err
	}
	if out.Rows, err = s.repo.ListPatients(ctx, nil, f, "name", true, 10_000, 0); err != nil {
		return Export{}, err
	}
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Export{}, err
	}

	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		return s.audit.Record(ctx, tx, a.Entry(s.clock.Now(), "exported", fmt.Sprintf("%d patients of %s", len(out.Rows), f.DepartmentID)))
	})
	return out, err
}

func (s *Service) withShares(ctx context.Context, tx domain.Tx, ps []Patient) error {
	if len(ps) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(ps))
	for i, p := range ps {
		ids[i] = p.ID
	}
	shares, err := s.repo.ActiveShares(ctx, tx, ids, s.clock.Now())
	if err != nil {
		return err
	}
	for i := range ps {
		ps[i].Shares = nil
		for _, sh := range shares {
			if sh.PatientID == ps[i].ID {
				ps[i].Shares = append(ps[i].Shares, sh)
			}
		}
	}
	return nil
}

type NewPatient struct {
	FirstName, LastName, Sex, DOB, BloodType string
	Ward                                     string
	Bed                                      *string
	AttendingID                              string
	Reason                                   string
	Allergies                                []string
	CNAS                                     string
	DepartmentID                             string
	Custom                                   map[string]any
}

var sexes = map[string]bool{"F": true, "M": true}

type admission struct {
	in        NewPatient
	dob       time.Time
	attending *Person
	custom    map[string]any
}

func (s *Service) check(ctx context.Context, in NewPatient, prefix string, fields map[string]string, staff []Person, cols map[string][]Column) admission {
	add := func(f, msg string) { fields[prefix+f] = msg }
	ad := admission{in: in}
	if strings.TrimSpace(in.FirstName) == "" {
		add("firstName", "Required")
	}
	if strings.TrimSpace(in.LastName) == "" {
		add("lastName", "Required")
	}
	if !sexes[in.Sex] {
		add("sex", "Use F or M")
	}
	if strings.TrimSpace(in.Ward) == "" {
		add("ward", "Required")
	}
	dob, err := time.Parse(time.DateOnly, in.DOB)
	switch {
	case err != nil:
		add("dob", "Use a date like 1990-05-24")
	case dob.After(s.clock.Now()):
		add("dob", "The date of birth is in the future")
	}
	ad.dob = dob
	if in.AttendingID != "" {
		id, err := uuid.Parse(in.AttendingID)
		for _, p := range staff {
			if err == nil && p.ID == id {
				ad.attending = &p
			}
		}
		if ad.attending == nil {
			add("attendingId", "Unknown staff member")
		}
	}
	columns, ok := cols[in.DepartmentID]
	if !ok {
		c, err := s.repo.Columns(ctx, nil, in.DepartmentID)
		d, derr := s.repo.Department(ctx, nil, in.DepartmentID)
		if derr != nil || err != nil {
			add("departmentId", "Unknown department")
			return ad
		}
		if d.Closed {
			add("departmentId", "This department is closed: admit the patient to another department")
			return ad
		}
		cols[in.DepartmentID], columns = c, c
	}
	ad.custom = map[string]any{}
	for _, c := range columns {
		if !c.BuiltIn {
			ad.custom[c.Key] = nil
		}
	}
	for k, v := range in.Custom {
		ad.custom[k] = v
	}
	if in.CNAS != "" {
		ad.custom["cnas"] = in.CNAS
	}
	for _, c := range columns {
		if c.Required && !c.BuiltIn && empty(ad.custom[c.Key]) {
			add("custom."+c.Key, "Required")
		}
	}
	return ad
}

func empty(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) == ""
}

func (s *Service) Admit(ctx context.Context, in NewPatient) (Record, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Record{}, err
	}
	staff, err := s.repo.StaffDirectory(ctx, nil)
	if err != nil {
		return Record{}, err
	}
	fields := map[string]string{}
	ad := s.check(ctx, in, "", fields, staff, map[string][]Column{})
	if len(fields) > 0 {
		return Record{}, &domain.ValidationError{Fields: fields}
	}
	now := s.clock.Now()
	var p Patient
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		ps, err := s.admit(ctx, tx, a, []admission{ad}, now)
		if err != nil {
			return err
		}
		p = ps[0]
		return s.audit.Record(ctx, tx, patientEntry(a, now, "admitted", p.Name()+" to "+p.Ward, p))
	})
	if err != nil {
		return Record{}, err
	}
	return s.record(ctx, nil, p.ID)
}

func (s *Service) Import(ctx context.Context, rows []NewPatient) ([]Patient, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return nil, err
	}
	switch {
	case len(rows) == 0:
		return nil, domain.Invalid("rows", "Nothing to import")
	case len(rows) > MaxImportRows:
		return nil, domain.Invalid("rows", fmt.Sprintf("Import at most %d rows at a time", MaxImportRows))
	}
	staff, err := s.repo.StaffDirectory(ctx, nil)
	if err != nil {
		return nil, err
	}
	fields, cols := map[string]string{}, map[string][]Column{}
	ads := make([]admission, len(rows))
	for i, in := range rows {
		ads[i] = s.check(ctx, in, "rows."+strconv.Itoa(i)+".", fields, staff, cols)
	}
	if len(fields) > 0 {
		return nil, &domain.ValidationError{Fields: fields}
	}
	now := s.clock.Now()
	var out []Patient
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if out, err = s.admit(ctx, tx, a, ads, now); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, a.Entry(now, "imported", fmt.Sprintf("%d patients", len(out))))
	})
	return out, err
}

func mrnPrefix(node string) string {
	n, _ := strconv.ParseUint(strings.TrimPrefix(node, "node-"), 36, 64)
	return fmt.Sprintf("%04d", n%10000)
}

func (s *Service) admit(ctx context.Context, tx domain.Tx, a domain.Actor, ads []admission, now time.Time) ([]Patient, error) {
	self, err := s.repo.Self(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := s.repo.LockMRN(ctx, tx); err != nil {
		return nil, err
	}
	prefix := mrnPrefix(self.Node)
	next, err := s.repo.NextMRNNumber(ctx, tx, prefix)
	if err != nil {
		return nil, err
	}
	out := make([]Patient, len(ads))
	for i, ad := range ads {
		in := ad.in
		var bed *string
		if in.Bed != nil && strings.TrimSpace(*in.Bed) != "" {
			bed = ptr(strings.TrimSpace(*in.Bed))
		}
		p := Patient{
			ID: s.ids.New(), MRN: fmt.Sprintf("%s-%d", prefix, next+i),
			FirstName: strings.TrimSpace(in.FirstName), LastName: strings.TrimSpace(in.LastName), Sex: in.Sex, DOB: ad.dob,
			BloodType: in.BloodType, Allergies: nonNil(in.Allergies), DepartmentID: in.DepartmentID, Ward: strings.TrimSpace(in.Ward),
			Bed: bed, Status: "admitted", AdmittedAt: now, Reason: strings.TrimSpace(in.Reason),
			DiagnosisCode: "—", DiagnosisLabel: "Pending diagnosis", Custom: ad.custom, Version: 1, UpdatedAt: now,
		}
		doctor := a.Name
		if ad.attending != nil {
			p.AttendingID, doctor = &ad.attending.ID, ad.attending.Name
		}
		if err := s.repo.InsertPatient(ctx, tx, p, now); err != nil {
			return nil, err
		}
		v := Version{ID: s.ids.New(), Number: 1, HTML: admissionNote(p), Summary: "Admission note", AuthorID: &a.StaffID, AuthorName: a.Name, CreatedAt: now}
		if err := s.repo.InsertVersion(ctx, tx, p, v); err != nil {
			return nil, err
		}
		e := Event{ID: s.ids.New(), Kind: "admit", Actor: doctor, Text: "Admitted to " + p.Ward, Meta: ptr("Created on " + self.Node), At: now}
		if err := s.repo.InsertEvent(ctx, tx, p.ID, e); err != nil {
			return nil, err
		}
		out[i] = p
	}
	return out, nil
}

func admissionNote(p Patient) string {
	bed := ""
	if p.Bed != nil {
		bed = " · bed " + *p.Bed
	}
	allergy := "No known allergies."
	if len(p.Allergies) > 0 {
		allergy = "Known allergy: " + strings.Join(p.Allergies, ", ") + "."
	}
	return "<h3>Admission note</h3><p>" + html.EscapeString("Admitted to "+p.Ward+bed+" for "+p.Reason+". "+allergy) + "</p>"
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

type PatientPatch struct {
	DepartmentID                                       *string // moves the patient; needs Ward too
	Ward, Status, BloodType, AttendingID, Reason, CNAS *string
	Bed                                                *string
	BedSet                                             bool
	Allergies                                          *[]string
	Custom                                             map[string]any
}

func (s *Service) Update(ctx context.Context, id uuid.UUID, version *int, p PatientPatch) (Record, error) {
	a, err := domain.ActorFrom(ctx)
	if err != nil {
		return Record{}, err
	}
	fields := map[string]string{}
	if p.Status != nil && !slices.Contains(Statuses, *p.Status) {
		fields["status"] = "Unknown status"
	}
	if p.Ward != nil && strings.TrimSpace(*p.Ward) == "" {
		fields["ward"] = "Required"
	}
	if p.DepartmentID != nil {
		d, err := s.repo.Department(ctx, nil, *p.DepartmentID)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			fields["departmentId"] = "Unknown department"
		case err != nil:
			return Record{}, err
		case d.Closed:
			fields["departmentId"] = "This department is closed: move the patient to another department"
		case p.Ward == nil:
			fields["ward"] = "Give the ward in the new department"
		}
	}
	var attending *uuid.UUID
	if p.AttendingID != nil {
		staff, err := s.repo.StaffDirectory(ctx, nil)
		if err != nil {
			return Record{}, err
		}
		pid, perr := uuid.Parse(*p.AttendingID)
		for _, st := range staff {
			if perr == nil && st.ID == pid {
				attending = &st.ID
			}
		}
		if attending == nil {
			fields["attendingId"] = "Unknown staff member"
		}
	}
	if len(fields) > 0 {
		return Record{}, &domain.ValidationError{Fields: fields}
	}
	now := s.clock.Now()
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		cur, err := s.writable(ctx, tx, id)
		if err != nil {
			return err
		}
		if version != nil && *version != cur.Version {
			return domain.ErrConflict
		}
		var changed []string
		if p.DepartmentID != nil && *p.DepartmentID != cur.DepartmentID {
			cur.DepartmentID, changed = *p.DepartmentID, append(changed, "department "+*p.DepartmentID)
			if !p.BedSet {
				cur.Bed = nil // the old bed belongs to the old department
			}
		}
		if p.Ward != nil {
			cur.Ward, changed = strings.TrimSpace(*p.Ward), append(changed, "ward")
		}
		if p.BedSet {
			cur.Bed, changed = p.Bed, append(changed, "bed")
		}
		if p.Status != nil {
			if *p.Status == "discharged" && cur.Status != "discharged" {
				cur.DischargedAt = &now
			}
			cur.Status, changed = *p.Status, append(changed, "status")
		}
		if p.BloodType != nil {
			cur.BloodType, changed = *p.BloodType, append(changed, "bloodType")
		}
		if attending != nil {
			cur.AttendingID, changed = attending, append(changed, "attendingId")
		}
		if p.Reason != nil {
			cur.Reason, changed = *p.Reason, append(changed, "reason")
		}
		if p.Allergies != nil {
			cur.Allergies, changed = nonNil(*p.Allergies), append(changed, "allergies")
		}
		if cur.Custom == nil {
			cur.Custom = map[string]any{}
		}
		for k, v := range p.Custom {
			cur.Custom[k] = v
			changed = append(changed, k)
		}
		if p.CNAS != nil {
			cur.Custom["cnas"] = *p.CNAS
			changed = append(changed, "cnas")
		}
		cols, err := s.repo.Columns(ctx, tx, cur.DepartmentID)
		if err != nil {
			return err
		}
		for _, c := range cols {
			if _, touched := p.Custom[c.Key]; c.Required && !c.BuiltIn && (touched || (c.Key == "cnas" && p.CNAS != nil)) && empty(cur.Custom[c.Key]) {
				return domain.Invalid("custom."+c.Key, "Required")
			}
		}
		ok, err := s.repo.UpdatePatient(ctx, tx, cur, cur.Version, now)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrConflict
		}
		return s.audit.Record(ctx, tx, patientEntry(a, now, "edited", cur.Name()+" · "+strings.Join(changed, ", "), cur))
	})
	if err != nil {
		return Record{}, err
	}
	return s.record(ctx, nil, id)
}

func (s *Service) writable(ctx context.Context, tx domain.Tx, id uuid.UUID) (Patient, error) {

	return s.repo.PatientForUpdate(ctx, tx, id)
}
