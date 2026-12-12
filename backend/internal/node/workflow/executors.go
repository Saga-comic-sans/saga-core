package workflow

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/hikiuzrx/saga/internal/node/domain"
)

// anyDoctor is the executor role that every physician and resident fills.
const anyDoctor = "Any doctor"

// canExecute reports whether a staff member may launch or answer a workflow:
// administrators always, everyone when it lists no roles, otherwise only its
// roles (FR-WFL-003).
func canExecute(roles []string, role string, admin bool) bool {
	if admin || len(roles) == 0 || slices.Contains(roles, role) {
		return true
	}
	r := strings.ToLower(role)
	return slices.Contains(roles, anyDoctor) && (strings.Contains(r, "physician") || strings.Contains(r, "doctor") || strings.Contains(r, "resident"))
}

// requireExecutor checks the actor may act on w. Accepting also needs an open department: a closed one cannot deliver,
// so the request stays open for another department or hospital. Launching and declining stay allowed.
func (s *Service) requireExecutor(ctx context.Context, tx domain.Tx, a domain.Actor, w Workflow, accepting bool) error {
	role, admin, closed, err := s.d.Repo.Executor(ctx, tx, a.StaffID)
	if err != nil {
		return err
	}
	if !canExecute(w.Roles, role, admin) {
		return fmt.Errorf("%s may not act on %s (executors: %s): %w", role, w.Code, strings.Join(w.Roles, ", "), domain.ErrForbidden)
	}
	if accepting && closed && !admin {
		return domain.Invalid("status", "Your department is closed: leave this request to another department or hospital, or decline it")
	}
	return nil
}

// stage orders targets nearest first and splits them into the hospitals asked
// now (the first maxResponders) and the ones that wait for a decline. Without
// nearest first every target is asked at once.
func stage(self Peer, targets []Peer, nearestFirst bool, maxResponders int) (ask, wait []Peer) {
	if !nearestFirst || maxResponders <= 0 || len(targets) <= maxResponders {
		return targets, nil
	}
	sorted := slices.Clone(targets)
	sort.SliceStable(sorted, func(i, j int) bool { return distance(self, sorted[i]) < distance(self, sorted[j]) })
	return sorted[:maxResponders], sorted[maxResponders:]
}

// distance is the great-circle distance in km; unknown positions sort last.
func distance(a, b Peer) float64 {
	if a.Lat == nil || a.Lng == nil || b.Lat == nil || b.Lng == nil {
		return math.Inf(1)
	}
	const r = 6371.0
	rad := math.Pi / 180
	dLat, dLng := (*b.Lat-*a.Lat)*rad, (*b.Lng-*a.Lng)*rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(*a.Lat*rad)*math.Cos(*b.Lat*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * r * math.Asin(math.Sqrt(h))
}
