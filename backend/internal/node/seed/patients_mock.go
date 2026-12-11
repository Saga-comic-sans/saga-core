package seed

import (
	"fmt"
	"strconv"
	"strings"
)

// This file is web/src/mocks/seed/patients.ts: the same generator, seed and
// call order, so names, MRNs, statuses, wards, beds and diagnoses match the
// mock-backed app. Keep every r.* call in the mock's order.

type mockColumn struct {
	key, label, typ string
	builtIn, shared bool
	format          string
}

// defaultColumns is the mock's defaultColumns: built-ins plus the CNAS column.
var defaultColumns = []mockColumn{
	{"mrn", "MRN", "text", true, false, ""},
	{"patient", "Patient", "text", true, false, ""},
	{"ageSex", "Age · Sex", "text", true, false, ""},
	{"blood", "Blood", "select", true, false, ""},
	{"ward", "Ward · Bed", "text", true, false, ""},
	{"attending", "Attending", "person", true, false, ""},
	{"status", "Status", "select", true, false, ""},
	{"allergies", "Allergies", "text", true, false, ""},
	{"cnas", "CNAS no.", "number", false, true, "## #### #### ##"},
}

var (
	firstF    = []string{"Amina", "Lina", "Meriem", "Nour", "Sarah", "Imane", "Yasmine", "Rania", "Kenza", "Ines", "Selma", "Houria", "Fatima", "Khadidja", "Asma", "Zineb", "Lamia", "Wafa", "Nesrine", "Malika"}
	firstM    = []string{"Karim", "Rachid", "Omar", "Walid", "Yacine", "Sofiane", "Mehdi", "Amine", "Bilal", "Nassim", "Riad", "Hamza", "Ilyes", "Mourad", "Farid", "Salim", "Anis", "Djamel", "Khaled", "Lotfi"}
	lastNames = []string{"Belkacem", "Mansouri", "Bouzid", "Ouali", "Ziani", "Bensalem", "Chergui", "Hamidi", "Benali", "Kaci", "Messaoudi", "Brahimi", "Boumediene", "Lounis", "Hadjadj", "Taleb", "Mebarki", "Saadi", "Amrani", "Guerroudj", "Djellouli", "Bouchareb", "Khaldi", "Mahdi", "Rezig", "Belaid", "Slimani", "Benyahia", "Ait Ahmed", "Zitouni"}
	wilayas   = []string{"Alger", "Blida", "Boumerdès", "Tipaza", "Tizi Ouzou", "Médéa", "Bouira"}
	bloodW    = []weight[string]{{"O+", 36}, {"A+", 30}, {"B+", 14}, {"AB+", 5}, {"O−", 7}, {"A−", 5}, {"B−", 2}, {"AB−", 1}}
	allergyL  = []string{"Penicillin", "Latex", "Aspirin", "Iodine", "Sulfa", "Ibuprofen", "Peanuts"}
)

// deptOrder is Object.entries(COUNTS): the order patients are generated in.
var deptOrder = []string{"cardiology", "emergency", "icu", "pediatrics", "maternity", "surgery", "oncology"}

var deptCounts = map[string]int{"cardiology": 64, "emergency": 42, "icu": 18, "pediatrics": 30, "maternity": 26, "surgery": 34, "oncology": 28}

var diagnoses = map[string][][3]string{
	"cardiology": {{"I21.4", "NSTEMI", "chest pain"}, {"I50.0", "Heart failure", "heart failure"}, {"I48", "Atrial fibrillation", "arrhythmia"}, {"I10", "Hypertension", "hypertension"}, {"I20.0", "Unstable angina", "angina"}, {"I21.0", "STEMI", "STEMI"}},
	"emergency":  {{"S06.0", "Concussion", "head trauma"}, {"R07.4", "Chest pain", "chest pain"}, {"J18.9", "Pneumonia", "fever and cough"}, {"S72.0", "Hip fracture", "fall"}, {"K35.8", "Appendicitis", "abdominal pain"}},
	"icu":        {{"J96.0", "Respiratory failure", "respiratory distress"}, {"A41.9", "Sepsis", "sepsis"}, {"I46.9", "Cardiac arrest", "post-arrest care"}, {"S06.5", "Subdural haematoma", "head trauma"}},
	"pediatrics": {{"J21.9", "Bronchiolitis", "bronchiolitis"}, {"A09", "Gastroenteritis", "dehydration"}, {"J45.9", "Asthma", "asthma attack"}, {"E10.1", "Diabetic ketoacidosis", "DKA"}},
	"maternity":  {{"O80", "Normal delivery", "labour"}, {"O14.1", "Pre-eclampsia", "pre-eclampsia"}, {"O82", "Caesarean section", "planned C-section"}, {"O24.4", "Gestational diabetes", "glucose monitoring"}},
	"surgery":    {{"K80.2", "Gallstones", "cholecystectomy"}, {"K40.9", "Inguinal hernia", "hernia repair"}, {"M17.1", "Knee arthrosis", "knee replacement"}, {"K56.6", "Bowel obstruction", "obstruction"}},
	"oncology":   {{"C50.9", "Breast cancer", "chemotherapy cycle"}, {"C34.9", "Lung cancer", "staging"}, {"C18.9", "Colon cancer", "post-op follow-up"}, {"C91.0", "Acute leukaemia", "induction"}},
}

var wards = map[string][]string{
	"cardiology": {"Cardio A", "Cardio B", "ICU"},
	"emergency":  {"ER bay", "Observation", "Resus"},
	"icu":        {"ICU"},
	"pediatrics": {"Peds A", "Peds B"},
	"maternity":  {"Labour", "Post-natal"},
	"surgery":    {"Surgery A", "Surgery B", "Recovery"},
	"oncology":   {"Onco day unit", "Onco ward"},
}

var doctors = map[string][]string{
	"cardiology": {"s-haddad", "s-rahmani", "s-saidi"},
	"emergency":  {"s-cherif", "s-hamdi"},
	"icu":        {"s-saidi"},
	"pediatrics": {"s-boudiaf"},
	"maternity":  {"s-benmansour"},
	"surgery":    {"s-bensalah"},
	"oncology":   {"s-toumi"},
}

type featured struct {
	mrn, first, last, sex, blood, ward, bed, attending, status string
	allergies                                                  []string
	cnas, reason                                               string
	age                                                        int
}

// featuredPatients are the named patients of the Figma screens (FEATURED and AGES).
var featuredPatients = []featured{
	{"0042-7781", "Amina", "Belkacem", "F", "O−", "Cardio B", "12B", "s-haddad", "admitted", []string{"Penicillin"}, "16 8204 1132 47", "chest pain", 34},
	{"0042-7790", "Karim", "Mansouri", "M", "A+", "ICU", "03", "s-rahmani", "critical", nil, "15 6619 0873 12", "CABG, post-op day 2", 58},
	{"0042-7802", "Lina", "Bouzid", "F", "B+", "Outpatient", "", "s-haddad", "outpatient", []string{"Latex"}, "19 3301 4458 90", "consultation", 27},
	{"0042-7815", "Rachid", "Ouali", "M", "AB−", "Cardio B", "07A", "s-saidi", "observation", []string{"Aspirin"}, "14 0127 5563 08", "arrhythmia", 66},
	{"0042-7821", "Meriem", "Ziani", "F", "O+", "Discharged", "", "s-rahmani", "discharged", nil, "18 7742 0091 36", "discharged", 45},
	{"0042-7836", "Nour", "Bensalem", "F", "A−", "Cardio A", "11", "s-haddad", "admitted", nil, "17 5520 3384 61", "transferred from CHU Oran", 39},
	{"0042-7840", "Omar", "Chergui", "M", "O−", "ICU", "02", "s-saidi", "critical", []string{"Iodine"}, "13 9902 1176 25", "STEMI", 71},
	{"0042-7857", "Sarah", "Hamidi", "F", "B−", "Outpatient", "", "s-rahmani", "outpatient", nil, "20 1146 8820 73", "consultation", 31},
	{"0042-7863", "Walid", "Benali", "M", "A+", "Cardio B", "14", "s-haddad", "admitted", []string{"Penicillin"}, "16 4410 2297 54", "heart failure", 52},
	{"0042-7871", "Imane", "Kaci", "F", "AB+", "Cardio A", "06", "s-saidi", "transfer", []string{"Sulfa"}, "15 8835 6602 19", "awaiting transfer to EPH Blida", 63},
}

type mockVital struct{ label, value, unit, rng, state string }

type mockMed struct{ name, dose, frequency, prescribedBy, since string }

var meds = map[string][]mockMed{
	"cardiology": {
		{"Bisoprolol", "2.5 mg", "Once daily", "Dr. Haddad", "2 Dec"},
		{"Aspirin", "100 mg", "Once daily", "Dr. Haddad", "2 Dec"},
		{"Atorvastatin", "40 mg", "At night", "Dr. Saidi", "3 Dec"},
		{"Enoxaparin", "4000 IU", "SC every 12 h", "Dr. Saidi", "3 Dec"},
	},
	"emergency": {{"Paracetamol", "1 g", "Every 6 h", "Dr. Cherif", "Today"}},
	"icu": {
		{"Noradrenaline", "0.1 µg/kg/min", "Continuous", "Dr. Saidi", "Yesterday"},
		{"Propofol", "2 mg/kg/h", "Continuous", "Dr. Saidi", "Yesterday"},
	},
	"pediatrics": {{"Salbutamol", "2.5 mg", "Nebulised every 4 h", "Dr. Boudiaf", "Today"}},
	"maternity":  {{"Oxytocin", "5 IU", "Once", "Dr. Benmansour", "Today"}},
	"surgery":    {{"Cefazolin", "2 g", "Every 8 h", "Dr. Bensalah", "Yesterday"}},
	"oncology":   {{"Ondansetron", "8 mg", "Every 12 h", "Dr. Toumi", "Cycle 3"}},
}

// mockPatient is one generated patient; times are kept relative (days, minutes ago).
type mockPatient struct {
	index                                     int // position within its department
	mrn, first, last, sex, dept               string
	age, dobMonth, dobDay                     int // dob = (2026-age)-(dobMonth+1)-dobDay
	status, ward, bed, attending, doctor      string
	dx                                        [3]string
	blood                                     string
	allergies                                 []string
	cnas, phone, wilaya, reason               string
	admittedDays, admittedHour, updatedMinAgo int
	sharedWith                                string // mock hospital id or ""
	vitals                                    []mockVital
	meds                                      []mockMed
}

func staffName(mock string) string {
	for _, s := range staff {
		if s.id == mock {
			return s.name
		}
	}
	return mock
}

func pad2(n int) string { return fmt.Sprintf("%02d", n) }

// mockPatients is seedPatients() of the mock.
func mockPatients() []mockPatient {
	r := newRng(20261211)
	var out []mockPatient
	seq := 7900
	for di, dept := range deptOrder {
		for i := 0; i < deptCounts[dept]; i++ {
			var f *featured
			if dept == "cardiology" && i < len(featuredPatients) {
				f = &featuredPatients[i]
			}
			p := mockPatient{index: i, dept: dept}
			if f != nil {
				p.sex = f.sex
			} else if r.chance(0.5) {
				p.sex = "F"
			} else {
				p.sex = "M"
			}
			if f != nil {
				p.first = f.first
			} else if p.sex == "F" {
				p.first = pick(r, firstF)
			} else {
				p.first = pick(r, firstM)
			}
			if f != nil {
				p.last = f.last
			} else {
				p.last = pick(r, lastNames)
			}
			switch {
			case f != nil:
				p.age = f.age
			case dept == "pediatrics":
				p.age = r.int(1, 15)
			case dept == "maternity":
				p.age = r.int(19, 41)
			default:
				p.age = r.int(18, 88)
			}
			if f != nil {
				p.status = f.status
			} else if dept == "icu" {
				p.status = weighted(r, []weight[string]{{"critical", 5}, {"admitted", 8}, {"observation", 3}, {"transfer", 1}})
			} else {
				p.status = weighted(r, []weight[string]{{"admitted", 26}, {"outpatient", 30}, {"observation", 6}, {"discharged", 14}, {"critical", 3}, {"transfer", 2}})
			}
			p.dx = pick(r, diagnoses[dept])
			switch {
			case f != nil:
				p.ward = f.ward
			case p.status == "outpatient":
				p.ward = "Outpatient"
			case p.status == "discharged":
				p.ward = "Discharged"
			default:
				p.ward = pick(r, wards[dept])
			}
			switch {
			case f != nil:
				p.bed = f.bed
			case p.status == "outpatient" || p.status == "discharged":
			default:
				p.bed = pad2(r.int(1, 24))
				if r.chance(0.3) {
					p.bed += pick(r, []string{"A", "B"})
				}
			}
			if f != nil {
				p.attending = f.attending
			} else {
				p.attending = pick(r, doctors[dept])
			}
			p.doctor = staffName(p.attending)
			p.dobMonth = r.int(0, 11)
			p.dobDay = r.int(1, 28)
			if p.status == "outpatient" {
				p.admittedDays = r.int(0, 3)
			} else {
				p.admittedDays = r.int(0, 12)
			}
			if f != nil {
				p.mrn = f.mrn
			} else {
				p.mrn = fmt.Sprintf("00%d-%d", 42+di, seq)
				seq++
			}
			if f != nil {
				p.blood = f.blood
			} else {
				p.blood = weighted(r, bloodW)
			}
			switch {
			case f != nil:
				p.allergies = f.allergies
			case r.chance(0.28):
				p.allergies = []string{pick(r, allergyL)}
			}
			if f != nil {
				p.cnas = f.cnas
			} else {
				a, b, c, d := r.int(10, 21), r.int(1000, 9999), r.int(1000, 9999), r.int(0, 99)
				p.cnas = fmt.Sprintf("%d %d %d %s", a, b, c, pad2(d))
			}
			p1 := pick(r, []string{"5", "6", "7"})
			p2, p3, p4, p5 := r.int(10, 99), r.int(10, 99), r.int(10, 99), r.int(10, 99)
			p.phone = fmt.Sprintf("+213 %s%d %d %d %d", p1, p2, p3, p4, p5)
			p.wilaya = pick(r, wilayas)
			p.admittedHour = r.int(7, 22)
			if f != nil {
				p.reason = f.reason
			} else {
				p.reason = p.dx[2]
			}
			switch {
			case f != nil && f.mrn == "0042-7781":
				p.sharedWith = "oran"
			case r.chance(0.12):
				p.sharedWith = pick(r, []string{"oran", "constantine", "tizi"})
			}
			p.updatedMinAgo = r.int(1, 60*30)
			p.vitals = vitalsFor(p.status, r)
			p.meds = meds[dept]
			if p.status == "outpatient" {
				p.meds = p.meds[:1]
			}
			out = append(out, p)
		}
	}
	return out
}

func vitalsFor(status string, r *rng) []mockVital {
	crit := status == "critical"
	var hr, sys, spo2 int
	var temp float64
	if crit {
		hr = r.int(104, 128)
	} else {
		hr = r.int(62, 94)
	}
	if crit {
		sys = r.int(88, 100)
	} else {
		sys = r.int(112, 138)
	}
	if crit {
		spo2 = r.int(88, 93)
	} else {
		spo2 = r.int(95, 99)
	}
	if crit {
		temp = 37.8 + r.next()*1.1
	} else {
		temp = 36.4 + r.next()*0.9
	}
	t := strconv.FormatFloat(temp, 'f', 1, 64)
	dia := r.int(64, 88)
	hrState := "normal"
	if hr > 100 {
		hrState = "watch"
		if hr > 120 {
			hrState = "critical"
		}
	}
	bpState := "normal"
	if sys < 95 {
		bpState = "watch"
	}
	spState := "normal"
	if spo2 < 92 {
		spState = "critical"
	} else if spo2 < 95 {
		spState = "watch"
	}
	tState := "normal"
	if tv, _ := strconv.ParseFloat(t, 64); tv > 38 {
		tState = "watch"
	}
	return []mockVital{
		{"Heart rate", strconv.Itoa(hr), "bpm", "60–100", hrState},
		{"Blood pressure", fmt.Sprintf("%d/%d", sys, dia), "mmHg", "90–140", bpState},
		{"SpO₂", strconv.Itoa(spo2), "%", "≥ 95", spState},
		{"Temperature", t, "°C", "36.1–37.5", tState},
	}
}

// recordHTML is the mock's recordHtml(p, doctor), stored as-is.
func recordHTML(p mockPatient) string {
	var rows strings.Builder
	for _, m := range p.meds {
		fmt.Fprintf(&rows, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%s · %s</td></tr>", m.name, m.dose, m.frequency, m.prescribedBy, m.since)
	}
	night := "Stable overnight. Pain-free since day 2, mobilising with assistance."
	if p.status == "critical" {
		night = "Haemodynamically unstable overnight, on vasopressor support. Lactate 3.1 mmol/L."
	}
	allergy := "No known allergies."
	if len(p.allergies) > 0 {
		allergy = "Known allergy: " + strings.Join(p.allergies, ", ") + "."
	}
	return strings.Join([]string{
		"<h3>Clinical notes · 10 Dec 2026</h3>",
		fmt.Sprintf("<p>%s Reviewed on the morning round by %s.</p>", night, p.doctor),
		"<p>Plan: repeat ECG at 18:00, then titrate treatment according to the result.</p>",
		"<h3>Reason for admission</h3>",
		fmt.Sprintf("<p>%s (%s). Admitted for %s. %s</p>", p.dx[1], p.dx[0], p.reason, allergy),
		"<h3>Current treatment</h3>",
		"<table><tbody><tr><th>Medication</th><th>Dose</th><th>Frequency</th><th>Prescribed</th></tr>" + rows.String() + "</tbody></table>",
		"<h3>History</h3>",
		"<ul><li>Hypertension, treated since 2019</li><li>Non-smoker</li><li>No previous surgery</li></ul>",
	}, "")
}
