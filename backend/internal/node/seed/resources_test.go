package seed

import (
	"fmt"
	"testing"
)

// The expected rows come from running seedResources() of
// web/src/mocks/seed/resources.ts; the generator runs in the same order, so a
// later row only matches when every earlier draw did.
func TestMockResourcesMatchTheMocks(t *testing.T) {
	t.Parallel()
	list := mockResources()
	byType := map[string]int{}
	shared := 0
	byID := map[string]mockResource{}
	for _, m := range list {
		byType[m.typ]++
		if m.shared {
			shared++
		}
		byID[m.mockID] = m
	}
	if len(list) != 173 || byType["bed"] != 88 || byType["equipment"] != 35 || byType["blood"] != 15 || byType["pharmacy"] != 35 || shared != 35 {
		t.Fatalf("counts = %d %v shared %d, want 173 beds 88 equipment 35 blood 15 pharmacy 35 shared 35", len(list), byType, shared)
	}
	n := func(p *int32) string {
		if p == nil {
			return ""
		}
		return fmt.Sprint(*p)
	}
	cases := []struct{ id, want string }{
		{"bed-cardiology-12", "BED-CARD-12B|Bed 12B|Cleaned at 08:40 · ready|Cardio B · floor 3|available|||false"},
		{"bb-cardiology-0", "BB-ONEG-CAR|O− packed red cells|Safety stock: 10 units|Blood bank · fridge 2|low|8|10|false"},
		{"eq-icu-0", "VEN-IC-01|Ventilator · Hamilton C3|Offered to the network|ICU · bay 2|available|||true"},
		{"bb-icu-3", "BB-PLT-ICU|Platelets|Reserved for OR 3 at 14:00|Blood bank · agitator|reserved|6|4|false"},
		{"ph-maternity-1", "PH-AMIO-MA|Amiodarone 150 mg|Reorder point 40 · reorder in 3 days|Pharmacy · shelf B|low|36|40|false"},
		{"eq-surgery-2", "ECG-SU-03|ECG monitor · Philips MX450|Calibration due|Surgery A · bay 4|maintenance|||false"},
		{"bed-oncology-12", "BED-ONCO-12|Bed 12|Cleaned at 08:10 · ready|Onco ward · floor 2|available|||true"},
	}
	for _, c := range cases {
		m := byID[c.id]
		got := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%t", m.code, m.name, m.sub, m.location, m.status, n(m.quantity), n(m.threshold), m.shared)
		if got != c.want {
			t.Errorf("%s = %q, want %q", c.id, got, c.want)
		}
	}
}
