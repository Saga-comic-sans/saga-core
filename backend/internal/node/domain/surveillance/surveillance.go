// Package surveillance is the outbreak surveillance module (FR-PUB-001). Each
// hospital counts its own admissions per syndrome, compares the last 24 h with
// a recent baseline (detector.go) and raises an alert when they rise well above
// it. Only counts leave this package, never patient rows.
//
// Messaging between hospitals is not built yet: alerts are sent through the
// Network interface, and the node wires LocalOnly, which sends nothing. See
// docs/outbreak-surveillance.md.
package surveillance

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// Alert statuses. Open and acknowledged alerts are live.
const (
	StatusOpen         = "open"
	StatusAcknowledged = "acknowledged"
	StatusResolved     = "resolved"
	StatusDismissed    = "dismissed"
)

// dismissQuiet is how long a dismissed alert keeps its syndrome from reopening.
const dismissQuiet = 24 * time.Hour

// listLimit bounds the alert list.
const listLimit = 100

// Hospital is the hospital that raised an alert (its home hospital).
type Hospital struct {
	ID     uuid.UUID
	Node   string
	Name   string
	IsSelf bool
}

// Alert is a rise of one syndrome at one hospital. Only its home hospital
// writes it; the others will hold read-only replicas.
type Alert struct {
	ID             uuid.UUID
	Hospital       Hospital
	Syndrome       Syndrome
	Status         string
	Severity       string
	Method         string
	Observed       int
	Expected       float64
	Score          float64
	PeakObserved   int
	PeakScore      float64
	WindowEnd      time.Time
	DetectedAt     time.Time
	EvaluatedAt    time.Time
	AcknowledgedBy *uuid.UUID
	AcknowledgedAt *time.Time
	ClosedAt       *time.Time
	BroadcastAt    *time.Time // nil: not sent to other hospitals
	Version        int
}

// Live reports whether the alert is open or acknowledged.
func (a Alert) Live() bool { return a.Status == StatusOpen || a.Status == StatusAcknowledged }

// WindowCount is the number of admissions with one diagnosis code in one 24 h
// window (0 = the last 24 h).
type WindowCount struct {
	Window     int
	Code       string
	Admissions int
}

// Repo is what the module needs from storage.
type Repo interface {
	LockScan(ctx context.Context, tx domain.Tx) error
	SelfHospital(ctx context.Context, tx domain.Tx) (Hospital, error)
	CountAdmissions(ctx context.Context, tx domain.Tx, home uuid.UUID, since, until time.Time) ([]WindowCount, error)
	LiveAlertsOf(ctx context.Context, tx domain.Tx, home uuid.UUID) ([]Alert, error)
	RecentlyDismissed(ctx context.Context, tx domain.Tx, home uuid.UUID, s Syndrome, since time.Time) (bool, error)
	InsertAlert(ctx context.Context, tx domain.Tx, a Alert) error
	// UpdateAlert writes a when the stored version is a.Version; ErrConflict otherwise.
	UpdateAlert(ctx context.Context, tx domain.Tx, a Alert, now time.Time) error
	Alert(ctx context.Context, tx domain.Tx, id uuid.UUID) (Alert, error)
	ListAlerts(ctx context.Context, tx domain.Tx, liveOnly bool, limit int) ([]Alert, error)
}

// Network tells the other hospitals about this hospital's alerts. Publish must
// not block on the WAN.
type Network interface {
	Publish(ctx context.Context, alerts []Alert) error
}

// LocalOnly is the Network while messaging between hospitals does not exist:
// it sends nothing, so alerts stay on this node.
type LocalOnly struct{}

// Publish sends nothing.
func (LocalOnly) Publish(context.Context, []Alert) error { return nil }

// Service runs the surveillance use cases.
type Service struct {
	txr   domain.TxRunner
	repo  Repo
	audit domain.Auditor
	clock domain.Clock
	ids   domain.IDs
	net   Network
}

// NewService wires the surveillance module.
func NewService(txr domain.TxRunner, repo Repo, audit domain.Auditor, clock domain.Clock, ids domain.IDs, net Network) *Service {
	return &Service{txr: txr, repo: repo, audit: audit, clock: clock, ids: ids, net: net}
}

// ScanResult counts what one scan changed.
type ScanResult struct {
	Opened, Updated, Resolved int
	At                        time.Time
}

// ScanNow runs a scan for the signed-in member (the "Scan now" button).
func (s *Service) ScanNow(ctx context.Context) (ScanResult, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return ScanResult{}, err
	}
	return s.Scan(ctx)
}

// Scan evaluates every syndrome of this hospital and opens, updates or
// resolves its alerts, in one transaction, as the system. Changed alerts are
// handed to the Network after the commit.
func (s *Service) Scan(ctx context.Context) (ScanResult, error) {
	now := s.clock.Now()
	res := ScanResult{At: now}
	var changed []Alert
	err := s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		if err := s.repo.LockScan(ctx, tx); err != nil {
			return err
		}
		self, err := s.repo.SelfHospital(ctx, tx)
		if err != nil {
			return fmt.Errorf("self hospital: %w", err)
		}
		series, err := s.series(ctx, tx, self.ID, now)
		if err != nil {
			return err
		}
		live, err := s.repo.LiveAlertsOf(ctx, tx, self.ID)
		if err != nil {
			return err
		}
		bySyndrome := make(map[Syndrome]Alert, len(live))
		for _, a := range live {
			a.Hospital = self
			bySyndrome[a.Syndrome] = a
		}
		for _, syn := range Syndromes {
			ev := Evaluate(series[syn])
			cur, isLive := bySyndrome[syn]
			var (
				a      Alert
				action string
			)
			switch {
			case isLive && ev.Score < clearScore:
				a, action = cur, "resolved"
				a.Status, a.ClosedAt = StatusResolved, &now
				a.Observed, a.Expected, a.Score, a.WindowEnd, a.EvaluatedAt = ev.Observed, ev.Expected, ev.Score, now, now
				res.Resolved++
			case isLive:
				if cur.Observed == ev.Observed && round2(cur.Score) == round2(ev.Score) {
					continue // nothing new since the last scan
				}
				a, action = cur, "updated"
				a.Observed, a.Expected, a.Score, a.WindowEnd, a.EvaluatedAt = ev.Observed, ev.Expected, ev.Score, now, now
				if ev.Score > a.PeakScore {
					a.PeakScore, a.PeakObserved = ev.Score, ev.Observed
				}
				a.Severity = severity(a.PeakScore)
				res.Updated++
			case ev.Level == LevelAlert:
				quiet, err := s.repo.RecentlyDismissed(ctx, tx, self.ID, syn, now.Add(-dismissQuiet))
				if err != nil {
					return err
				}
				if quiet {
					continue
				}
				a = Alert{
					ID: s.ids.New(), Hospital: self, Syndrome: syn, Status: StatusOpen, Severity: severity(ev.Score), Method: Method,
					Observed: ev.Observed, Expected: ev.Expected, Score: ev.Score, PeakObserved: ev.Observed, PeakScore: ev.Score,
					WindowEnd: now, DetectedAt: now, EvaluatedAt: now, Version: 1,
				}
				action = "raised"
				res.Opened++
			default:
				continue
			}
			if action == "raised" {
				err = s.repo.InsertAlert(ctx, tx, a)
			} else {
				err = s.repo.UpdateAlert(ctx, tx, a, now)
				a.Version++
			}
			if err != nil {
				return err
			}
			if err := s.audit.Record(ctx, tx, systemEntry(now, action, a)); err != nil {
				return err
			}
			changed = append(changed, a)
		}
		return nil
	})
	if err != nil {
		return ScanResult{}, err
	}
	if len(changed) > 0 {
		if err := s.net.Publish(ctx, changed); err != nil {
			return res, fmt.Errorf("publish alerts: %w", err)
		}
	}
	return res, nil
}

// series returns, per syndrome, the admissions of the last SeriesLength 24 h
// windows ending at until, oldest first.
func (s *Service) series(ctx context.Context, tx domain.Tx, home uuid.UUID, until time.Time) (map[Syndrome][]int, error) {
	since := until.Add(-SeriesLength * WindowHours * time.Hour)
	rows, err := s.repo.CountAdmissions(ctx, tx, home, since, until)
	if err != nil {
		return nil, fmt.Errorf("count admissions: %w", err)
	}
	out := make(map[Syndrome][]int, len(Syndromes))
	for _, syn := range Syndromes {
		out[syn] = make([]int, SeriesLength)
	}
	for _, r := range rows {
		syn, ok := Classify(r.Code)
		if !ok || r.Window < 0 || r.Window >= SeriesLength {
			continue
		}
		out[syn][SeriesLength-1-r.Window] += r.Admissions
	}
	return out, nil
}

// Point is one 24 h window of a signal. Expected and Threshold are nil until
// the series is long enough to have a baseline.
type Point struct {
	End        time.Time
	Admissions int
	Expected   *float64
	Threshold  *float64
}

// Signal is the trend of one syndrome at this hospital.
type Signal struct {
	Syndrome Syndrome
	Latest   Evaluation
	Points   []Point
}

// Signals returns the trend of every syndrome at this hospital.
func (s *Service) Signals(ctx context.Context) ([]Signal, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return nil, err
	}
	self, err := s.repo.SelfHospital(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("self hospital: %w", err)
	}
	now := s.clock.Now()
	series, err := s.series(ctx, nil, self.ID, now)
	if err != nil {
		return nil, err
	}
	out := make([]Signal, 0, len(Syndromes))
	for _, syn := range Syndromes {
		counts := series[syn]
		sig := Signal{Syndrome: syn, Latest: Evaluate(counts), Points: make([]Point, len(counts))}
		for i, c := range counts {
			p := Point{End: now.Add(-time.Duration(len(counts)-1-i) * WindowHours * time.Hour), Admissions: c}
			if ev := Evaluate(counts[:i+1]); ev.Ready {
				exp, thr := ev.Expected, ev.Threshold
				p.Expected, p.Threshold = &exp, &thr
			}
			sig.Points[i] = p
		}
		out = append(out, sig)
	}
	return out, nil
}

// ListAlerts returns this hospital's alerts and the replicas it holds, live
// first. liveOnly keeps open and acknowledged alerts.
func (s *Service) ListAlerts(ctx context.Context, liveOnly bool) ([]Alert, error) {
	if _, err := domain.ActorFrom(ctx); err != nil {
		return nil, err
	}
	return s.repo.ListAlerts(ctx, nil, liveOnly, listLimit)
}

// SetStatus acknowledges or dismisses a live alert of this hospital. version,
// when given, must be the stored version (If-Match).
func (s *Service) SetStatus(ctx context.Context, id uuid.UUID, version *int, status string) (Alert, error) {
	actor, err := domain.ActorFrom(ctx)
	if err != nil {
		return Alert{}, err
	}
	if status != StatusAcknowledged && status != StatusDismissed {
		return Alert{}, domain.Invalid("status", "Use acknowledged or dismissed")
	}
	now := s.clock.Now()
	var out Alert
	err = s.txr.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		a, err := s.repo.Alert(ctx, tx, id)
		if err != nil {
			return err
		}
		if version != nil && *version != a.Version {
			return domain.ErrConflict
		}
		// Single writer: another hospital's alert is a replica, read-only here.
		if !a.Hospital.IsSelf || !a.Live() || (status == StatusAcknowledged && a.Status == StatusAcknowledged) {
			return domain.ErrNotAllowed
		}
		a.Status = status
		if status == StatusAcknowledged {
			by := actor.StaffID
			a.AcknowledgedBy, a.AcknowledgedAt = &by, &now
		} else {
			a.ClosedAt = &now
		}
		if err := s.repo.UpdateAlert(ctx, tx, a, now); err != nil {
			return err
		}
		a.Version++
		e := actor.Entry(now, status, target(a))
		e.ObjectType, e.ObjectID = "surveillance_alert", &a.ID
		if err := s.audit.Record(ctx, tx, e); err != nil {
			return err
		}
		out = a
		return nil
	})
	if err != nil {
		return Alert{}, err
	}
	if err := s.net.Publish(ctx, []Alert{out}); err != nil {
		return out, fmt.Errorf("publish alert: %w", err)
	}
	return out, nil
}

func systemEntry(at time.Time, action string, a Alert) domain.AuditEntry {
	id := a.ID
	return domain.AuditEntry{ActorName: "System", Action: action, Target: target(a), ObjectType: "surveillance_alert", ObjectID: &id, At: at}
}

func target(a Alert) string {
	return fmt.Sprintf("outbreak alert %s (%d admissions in 24 h, expected %.1f)", a.Syndrome, a.Observed, a.Expected)
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }
