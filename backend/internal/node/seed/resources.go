package seed

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
)

// resourceDepts and resourceWards are DEPTS and WARD of web/src/mocks/seed/resources.ts.
var (
	resourceDepts = []string{"cardiology", "emergency", "icu", "pediatrics", "maternity", "surgery", "oncology"}
	resourceWards = map[string]string{
		"cardiology": "Cardio B", "emergency": "ER", "icu": "ICU", "pediatrics": "Peds A", "maternity": "Post-natal",
		"surgery": "Surgery A", "oncology": "Onco ward",
	}
	firstWord = regexp.MustCompile(`\s.*`)
)

// mockResource is one resource of seedResources(), before it gets a UUID.
type mockResource struct {
	mockID, code, name, sub, typ, group, location, status, dept string
	quantity, threshold                                         *int32
	shared                                                      bool
	updatedMin                                                  int
}

// mockResources is seedResources() of web/src/mocks/seed/resources.ts, with
// the generator called in the same order (object fields top to bottom, &&
// short-circuits). The mocks put no resource on loan, so there are no loans.
func mockResources() []mockResource {
	r := newRng(424242)
	var out []mockResource
	for _, d := range resourceDepts {
		ward := resourceWards[d]
		beds := 12
		switch d {
		case "icu":
			beds = 10
		case "cardiology":
			beds = 18
		}
		for i := 1; i <= beds; i++ {
			code := fmt.Sprintf("%02d", i)
			if d == "cardiology" && i == 12 {
				code += "B"
			}
			inUse := d == "icu" || r.chance(0.74)
			status := "in-use"
			if !inUse {
				status = "available"
				if r.chance(0.2) {
					status = "reserved"
				}
			}
			var sub string
			switch status {
			case "in-use":
				sub = fmt.Sprintf("Occupied since %d Dec", r.int(1, 9))
			case "reserved":
				sub = "Reserved for an incoming transfer"
			default:
				h := r.int(7, 9)
				sub = fmt.Sprintf("Cleaned at 0%d:%s · ready", h, pick(r, []string{"10", "25", "40"}))
			}
			location := fmt.Sprintf("%s · floor %d", ward, r.int(1, 3))
			shared := status == "available" && r.chance(0.5)
			prefix := strings.ToUpper(firstWord.ReplaceAllString(ward, ""))
			out = append(out, mockResource{
				mockID: fmt.Sprintf("bed-%s-%d", d, i), code: "BED-" + prefix[:min(4, len(prefix))] + "-" + code,
				name: "Bed " + code, sub: sub, typ: "bed", group: "Beds · " + ward, location: location, status: status,
				dept: d, shared: shared, updatedMin: r.int(2, 300),
			})
		}
		type equipment struct {
			name, code, status string
			shared             bool
		}
		vent := "in-use"
		if r.chance(0.5) {
			vent = "available"
		}
		ecg := "in-use"
		if r.chance(0.4) {
			ecg = "maintenance"
		}
		eq := []equipment{
			{"Ventilator · Hamilton C3", "VEN", vent, true},
			{"Defibrillator · Zoll R Series", "DEF", "ready", false},
			{"ECG monitor · Philips MX450", "ECG", ecg, false},
			{"Infusion pump · B. Braun", "INF", "in-use", false},
			{"Portable ultrasound · GE Vscan", "USG", "available", true},
		}
		for i, e := range eq {
			sub := ward
			switch {
			case e.status == "maintenance":
				sub = "Calibration due"
			case e.shared:
				sub = "Offered to the network"
			case e.status == "ready":
				sub = "Crash cart · checked today"
			}
			out = append(out, mockResource{
				mockID: fmt.Sprintf("eq-%s-%d", d, i), code: fmt.Sprintf("%s-%s-%02d", e.code, strings.ToUpper(ward[:2]), i+1),
				name: e.name, sub: sub, typ: "equipment", group: "Equipment", location: fmt.Sprintf("%s · bay %d", ward, i+2),
				status: e.status, dept: d, shared: e.shared, updatedMin: r.int(5, 900),
			})
		}
		if d == "cardiology" || d == "emergency" || d == "icu" {
			blood := []struct {
				name, code     string
				qty, threshold int32
			}{
				{"O− packed red cells", "BB-ONEG", 8, 10},
				{"A+ packed red cells", "BB-APOS", 22, 10},
				{"O+ packed red cells", "BB-OPOS", 31, 12},
				{"Platelets", "BB-PLT", 6, 4},
				{"Fresh frozen plasma", "BB-FFP", 14, 6},
			}
			for i, b := range blood {
				low, platelets := b.qty < b.threshold, b.name == "Platelets"
				var sub string
				switch {
				case low:
					sub = fmt.Sprintf("Safety stock: %d units", b.threshold)
				case platelets:
					sub = "Reserved for OR 3 at 14:00"
				default:
					sub = fmt.Sprintf("First expiry %d Dec", r.int(14, 28))
				}
				location := "Blood bank · agitator"
				if !platelets {
					location = fmt.Sprintf("Blood bank · fridge %d", r.int(1, 2))
				}
				status := "available"
				if low {
					status = "low"
				} else if platelets {
					status = "reserved"
				}
				q, t := b.qty, b.threshold
				out = append(out, mockResource{
					mockID: fmt.Sprintf("bb-%s-%d", d, i), code: b.code + "-" + strings.ToUpper(d[:3]), name: b.name, sub: sub,
					typ: "blood", group: "Blood bank", location: location, status: status, dept: d, quantity: &q, threshold: &t,
					shared: !low && !platelets, updatedMin: r.int(10, 120),
				})
			}
		}
		pharma := []struct {
			name           string
			qty, threshold int32
		}{
			{"Enoxaparin 4000 IU", 140, 60},
			{"Amiodarone 150 mg", 36, 40},
			{"Furosemide 40 mg", 210, 80},
			{"Ceftriaxone 1 g", 96, 50},
			{"Morphine 10 mg", 22, 20},
		}
		for i, p := range pharma {
			low := p.qty < p.threshold
			sub, status := fmt.Sprintf("Reorder point %d", p.threshold), "available"
			if low {
				sub, status = fmt.Sprintf("Reorder point %d · reorder in 3 days", p.threshold), "low"
			}
			q, t := p.qty, p.threshold
			out = append(out, mockResource{
				mockID: fmt.Sprintf("ph-%s-%d", d, i), code: fmt.Sprintf("PH-%s-%s", strings.ToUpper(p.name[:4]), strings.ToUpper(d[:2])),
				name: p.name, sub: sub, typ: "pharmacy", group: "Pharmacy", location: fmt.Sprintf("Pharmacy · shelf %c", rune('A'+i)),
				status: status, dept: d, quantity: &q, threshold: &t, updatedMin: r.int(30, 2000),
			})
		}
	}
	return out
}

// SeedResources inserts the resources of the mocks, owned by this node.
func SeedResources(ctx context.Context, q *sqlc.Queries, env *Env) error {
	home, err := q.SelfPeerID(ctx)
	if err != nil {
		return fmt.Errorf("self peer: %w", err)
	}
	for _, m := range mockResources() {
		at := env.minutesAgo(m.updatedMin)
		if err := q.InsertResource(ctx, sqlc.InsertResourceParams{
			ID: env.id(m.mockID), HomePeerID: home, DepartmentID: m.dept, Code: m.code, Name: m.name, Sub: m.sub,
			Type: m.typ, Group: m.group, Location: m.location, Status: m.status, Quantity: m.quantity,
			Threshold: m.threshold, Shared: m.shared, Hlc: domain.HLC(at), CreatedAt: at,
		}); err != nil {
			return fmt.Errorf("resource %s: %w", m.mockID, err)
		}
	}
	return nil
}
