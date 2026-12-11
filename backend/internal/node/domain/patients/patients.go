// Package patients is the patients and records module: the department patient
// list with its custom columns, admission and import, and the patient record
// (versions, sign, restore, comments, vitals, medications, files, shares).
package patients

import (
	"context"
	"io"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Statuses of a patient; the list tabs are "all" plus these.
var Statuses = []string{"admitted", "critical", "observation", "outpatient", "discharged", "transfer"}

// Column is one column of a department's patient table.
type Column struct {
	Key, Label, Type                  string
	BuiltIn, Visible, Required, Share bool
	Format                            *string
	Options                           []string
	Position                          int
}

// Patient is a patient row (the current stay included).
type Patient struct {
	ID             uuid.UUID
	OriginPeerID   *uuid.UUID // the node that sent it; nil = created here (there are no replicas)
	MRN            string
	FirstName      string
	LastName       string
	Sex            string
	DOB            time.Time
	BloodType      string
	Phone          string
	Wilaya         string
	Allergies      []string
	DepartmentID   string
	Ward           string
	Bed            *string
	AttendingID    *uuid.UUID
	Status         string
	AdmittedAt     time.Time
	DischargedAt   *time.Time
	Reason         string
	DiagnosisCode  string
	DiagnosisLabel string
	Custom         map[string]any
	Version        int
	UpdatedAt      time.Time
	Shares         []Share // active shares, filled by reads
}

// Name is "First Last".
func (p Patient) Name() string { return p.FirstName + " " + p.LastName }

// Version is one saved version of the record; the highest number is live.
type Version struct {
	ID           uuid.UUID
	Number       int
	HTML         string
	Summary      string
	AuthorID     *uuid.UUID
	AuthorName   string
	SignedByID   *uuid.UUID
	SignedAt     *time.Time
	RestoredFrom *uuid.UUID
	CreatedAt    time.Time
	RowVersion   int64 // optimistic-locking counter of the row, not the record version number
}

// Signed tells whether the version is locked.
func (v Version) Signed() bool { return v.SignedAt != nil }

// Event is an item of the record's Activity.
type Event struct {
	ID                uuid.UUID
	Kind, Actor, Text string
	Meta              *string
	At                time.Time
}

// Comment is a comment or a reply (ParentID set).
type Comment struct {
	ID         uuid.UUID
	ParentID   *uuid.UUID
	Section    string
	AuthorID   *uuid.UUID
	AuthorName string
	Body       string
	Mentions   []uuid.UUID
	Resolved   bool
	At         time.Time
}

// Vital is one reading.
type Vital struct {
	Label, Value, Unit, Range, State string
	TakenAt                          time.Time
	TakenBy                          *uuid.UUID
}

// Medication is a prescription; a stopped one has StoppedAt.
type Medication struct {
	ID                                  uuid.UUID
	Name, Dose, Frequency, PrescribedBy string
	Since                               time.Time
}

// File is an attachment stored on the node's disk.
type File struct {
	ID         uuid.UUID
	PatientID  uuid.UUID
	Name, Mime string
	Size       int64
	SHA256     []byte
	Path       string
	UploadedBy *uuid.UUID
	UploadedAt time.Time
}

// Share is a read-only share of a record with another hospital.
type Share struct {
	ID, PatientID, PeerID uuid.UUID
	Purpose               string
	GrantedBy             *uuid.UUID
	GrantedAt, ExpiresAt  time.Time
	RevokedAt             *time.Time
}

// Record is a patient with everything the record page shows.
type Record struct {
	Patient
	Live        Version
	Versions    []Version
	Events      []Event
	Comments    []Comment
	Vitals      []Vital
	Medications []Medication
}

// Department is what the module needs of a department.
type Department struct{ ID, Name, Head string }

// Peer is a hospital of the network.
type Peer struct {
	ID         uuid.UUID
	Node, Name string
	IsSelf     bool
}

// Person is a staff member's id and name.
type Person struct {
	ID   uuid.UUID
	Name string
}

// Notification is an in-app notification this module asks the Notifier for.
type Notification struct {
	ID          uuid.UUID
	StaffID     *uuid.UUID // nil = everyone on this node
	Kind        string     // record, alert
	Title, Body string
	Href        string
	At          time.Time
}

// OutboxEvent is a row of the outbox, published by the relay to other hospitals.
type OutboxEvent struct {
	ID            uuid.UUID
	Aggregate     string
	AggregateID   uuid.UUID
	Version       int
	HLC           int64
	Type          string
	SchemaVersion int
	Data          []byte
	ToPeers       []uuid.UUID
	At            time.Time
}

// Filter narrows a department's patient list.
type Filter struct {
	DepartmentID string
	Status       *string // the tab; nil = all
	Ward         *string
	Attending    *uuid.UUID
	Q            string
}

// Repo is what the module needs from storage. tx may be nil for a read
// outside a transaction. Missing rows are domain.ErrNotFound.
type Repo interface {
	Department(ctx context.Context, tx domain.Tx, id string) (Department, error)
	Self(ctx context.Context, tx domain.Tx) (Peer, error)
	Hospital(ctx context.Context, tx domain.Tx, id uuid.UUID) (Peer, error)
	StaffDirectory(ctx context.Context, tx domain.Tx) ([]Person, error)

	Columns(ctx context.Context, tx domain.Tx, dept string) ([]Column, error)
	Column(ctx context.Context, tx domain.Tx, dept, key string) (Column, error)
	ColumnKeyTaken(ctx context.Context, tx domain.Tx, dept, key string) (bool, error)
	NextColumnPosition(ctx context.Context, tx domain.Tx, dept string) (int, error)
	InsertColumn(ctx context.Context, tx domain.Tx, dept string, c Column, at time.Time) error
	UpdateColumn(ctx context.Context, tx domain.Tx, dept string, c Column) error
	DeleteColumn(ctx context.Context, tx domain.Tx, dept, key string) error
	AddCustomKey(ctx context.Context, tx domain.Tx, dept, key string) error

	LockMRN(ctx context.Context, tx domain.Tx) error
	NextMRNNumber(ctx context.Context, tx domain.Tx, prefix string) (int, error)
	InsertPatient(ctx context.Context, tx domain.Tx, p Patient, at time.Time) error
	Patient(ctx context.Context, tx domain.Tx, id uuid.UUID) (Patient, error)
	PatientForUpdate(ctx context.Context, tx domain.Tx, id uuid.UUID) (Patient, error)
	UpdatePatient(ctx context.Context, tx domain.Tx, p Patient, version int, at time.Time) (bool, error)
	TouchPatient(ctx context.Context, tx domain.Tx, id uuid.UUID, at time.Time) error
	ListPatients(ctx context.Context, tx domain.Tx, f Filter, sortKey string, asc bool, limit, offset int) ([]Patient, error)
	CountByStatus(ctx context.Context, tx domain.Tx, f Filter) (map[string]int, error)
	Wards(ctx context.Context, tx domain.Tx, dept string) ([]string, error)
	Attendings(ctx context.Context, tx domain.Tx, dept string) ([]Person, error)
	ActiveShares(ctx context.Context, tx domain.Tx, patientIDs []uuid.UUID, now time.Time) ([]Share, error)

	Versions(ctx context.Context, tx domain.Tx, patientID uuid.UUID) ([]Version, error)
	LiveVersion(ctx context.Context, tx domain.Tx, patientID uuid.UUID) (Version, error)
	Version(ctx context.Context, tx domain.Tx, id, patientID uuid.UUID) (Version, error)
	InsertVersion(ctx context.Context, tx domain.Tx, p Patient, v Version) error
	// SignVersion signs v if its row version is unchanged; false when it changed since it was read.
	SignVersion(ctx context.Context, tx domain.Tx, v Version, by uuid.UUID, at time.Time) (bool, error)
	Events(ctx context.Context, tx domain.Tx, patientID uuid.UUID) ([]Event, error)
	InsertEvent(ctx context.Context, tx domain.Tx, patientID uuid.UUID, e Event) error
	Comments(ctx context.Context, tx domain.Tx, patientID uuid.UUID) ([]Comment, error)
	Comment(ctx context.Context, tx domain.Tx, id, patientID uuid.UUID) (Comment, error)
	InsertComment(ctx context.Context, tx domain.Tx, patientID uuid.UUID, c Comment) error
	SetCommentResolved(ctx context.Context, tx domain.Tx, id uuid.UUID, resolved bool) error
	LatestVitals(ctx context.Context, tx domain.Tx, patientID uuid.UUID) ([]Vital, error)
	InsertVital(ctx context.Context, tx domain.Tx, id, patientID uuid.UUID, v Vital) error
	ActiveMedications(ctx context.Context, tx domain.Tx, patientID uuid.UUID) ([]Medication, error)
	ActiveMedicationByName(ctx context.Context, tx domain.Tx, patientID uuid.UUID, name string) (Medication, error)
	StopMedication(ctx context.Context, tx domain.Tx, id uuid.UUID, at time.Time) error
	InsertMedication(ctx context.Context, tx domain.Tx, patientID uuid.UUID, m Medication) error
	Files(ctx context.Context, tx domain.Tx, patientID uuid.UUID) ([]File, error)
	File(ctx context.Context, tx domain.Tx, id uuid.UUID) (File, error)
	InsertFile(ctx context.Context, tx domain.Tx, f File) error
	Share(ctx context.Context, tx domain.Tx, id, patientID uuid.UUID) (Share, error)
	InsertShare(ctx context.Context, tx domain.Tx, s Share) error
	RevokeShare(ctx context.Context, tx domain.Tx, id uuid.UUID, at time.Time) error

	InsertOutbox(ctx context.Context, tx domain.Tx, e OutboxEvent) error
}

// Blobs stores file contents on the node's disk.
type Blobs interface {
	// Save writes at most max bytes of r under a new name of its own; more is
	// a validation error. It returns the stored path, the size and the sha256.
	Save(ctx context.Context, r io.Reader, max int64) (path string, size int64, sum []byte, err error)
	Open(ctx context.Context, path string) (io.ReadCloser, error)
	Remove(ctx context.Context, path string) error
}

// MaxFileBytes caps one attachment (20 MiB).
const MaxFileBytes = 20 << 20

// Service runs the patients and records use cases.
type Service struct {
	txr   domain.TxRunner
	repo  Repo
	audit domain.Auditor
	clock domain.Clock
	ids   domain.IDs
	blobs Blobs
	// notify creates mention and alert notifications (preferences, live event).
	notify domain.Notifier

	presence presence
}

// NewService wires the module.
func NewService(txr domain.TxRunner, repo Repo, audit domain.Auditor, clock domain.Clock, ids domain.IDs, blobs Blobs, notify domain.Notifier) *Service {
	return &Service{txr: txr, repo: repo, audit: audit, clock: clock, ids: ids, blobs: blobs, notify: notify}
}

// patientEntry is an audit entry by a about patient p.
func patientEntry(a domain.Actor, at time.Time, action, target string, p Patient) domain.AuditEntry {
	e := a.Entry(at, action, target)
	id := p.ID
	e.ObjectType, e.ObjectID = "patient", &id
	return e
}

func ptr[T any](v T) *T { return &v }
