package seed

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
)

// Synthetic patients for the assistant demo, with a vitals history to chart.
// No real person. Remove this file (and the AssistantSeed* queries) once the
// patients seeder of feat/6-patients-records lands: the assistant reads the
// same patients, vitals and medications tables.

type demoVital struct {
	label, unit, rng string
	base, drift      float64 // value now, change per day (negative: was higher)
	second           float64 // diastolic base for blood pressure, 0 otherwise
	watch, critical  func(x float64) bool
	decimals         int
}

type demoPatient struct {
	mrn, first, last, sex, dob, blood, wilaya, dept, ward, bed, status, reason, code, label string
	allergies                                                                               []string
	admittedDays                                                                            int
	vitals                                                                                  []demoVital
	meds                                                                                    [][4]string // name, dose, frequency, prescriber
}

func hr(base, drift float64) demoVital {
	return demoVital{label: "Heart rate", unit: "bpm", rng: "60–100", base: base, drift: drift,
		watch: func(x float64) bool { return x > 100 || x < 55 }, critical: func(x float64) bool { return x > 130 || x < 45 }}
}

func bp(sys, dia, drift float64) demoVital {
	return demoVital{label: "Blood pressure", unit: "mmHg", rng: "90–140 / 60–90", base: sys, second: dia, drift: drift,
		watch: func(x float64) bool { return x > 140 || x < 90 }, critical: func(x float64) bool { return x > 180 || x < 80 }}
}

func spo2(base, drift float64) demoVital {
	return demoVital{label: "SpO2", unit: "%", rng: "95–100", base: base, drift: drift,
		watch: func(x float64) bool { return x < 95 }, critical: func(x float64) bool { return x < 90 }}
}

func temp(base, drift float64) demoVital {
	return demoVital{label: "Temperature", unit: "°C", rng: "36.1–37.5", base: base, drift: drift, decimals: 1,
		watch: func(x float64) bool { return x > 37.5 }, critical: func(x float64) bool { return x > 39.5 }}
}

var demoPatients = []demoPatient{
	{
		mrn: "0042-7781", first: "Karim", last: "Benali", sex: "M", dob: "1961-03-14", blood: "A+", wilaya: "Alger",
		dept: "cardiology", ward: "Cardio B", bed: "12", status: "critical", reason: "Chest pain, dyspnoea",
		code: "I21.4", label: "NSTEMI", allergies: []string{"Penicillin"}, admittedDays: 4,
		vitals: []demoVital{hr(118, 4), bp(165, 98, 3), spo2(92, -0.6), temp(37.4, 0.05)},
		meds:   [][4]string{{"Aspirin", "75 mg", "once daily", "Dr. Yacine Haddad"}, {"Bisoprolol", "2.5 mg", "once daily", "Dr. Yacine Haddad"}, {"Enoxaparin", "6000 IU", "twice daily", "Dr. Yacine Haddad"}},
	},
	{
		mrn: "0042-7790", first: "Amina", last: "Kaci", sex: "F", dob: "1988-11-02", blood: "O-", wilaya: "Blida",
		dept: "maternity", ward: "Maternity 2", bed: "4", status: "observation", reason: "Pre-eclampsia watch, 34 weeks",
		code: "O14.0", label: "Mild pre-eclampsia", admittedDays: 2,
		vitals: []demoVital{hr(92, 1), bp(148, 95, 2), spo2(98, 0), temp(36.9, 0)},
		meds:   [][4]string{{"Labetalol", "200 mg", "three times daily", "Dr. Houda Benmansour"}},
	},
	{
		mrn: "0042-7802", first: "Yacine", last: "Meziane", sex: "M", dob: "2015-06-21", blood: "B+", wilaya: "Tipaza",
		dept: "pediatrics", ward: "Peds A", bed: "7", status: "admitted", reason: "Fever and cough for 3 days",
		code: "J18.9", label: "Community-acquired pneumonia", allergies: []string{"Ibuprofen"}, admittedDays: 3,
		vitals: []demoVital{hr(104, -3), spo2(96, 0.5), temp(37.8, -0.4)},
		meds:   [][4]string{{"Amoxicillin", "500 mg", "three times daily", "Dr. Selma Boudiaf"}, {"Paracetamol", "250 mg", "every 6 hours if needed", "Dr. Selma Boudiaf"}},
	},
	{
		mrn: "0042-7815", first: "Leila", last: "Haddadi", sex: "F", dob: "1954-01-30", blood: "AB+", wilaya: "Alger",
		dept: "icu", ward: "ICU", bed: "3", status: "critical", reason: "Septic shock, urinary source",
		code: "A41.9", label: "Sepsis", admittedDays: 5,
		vitals: []demoVital{hr(124, 2), bp(86, 50, -2), spo2(91, -0.3), temp(39.1, 0.1)},
		meds:   [][4]string{{"Meropenem", "1 g", "every 8 hours", "Dr. Nadir Saidi"}, {"Noradrenaline", "0.1 µg/kg/min", "continuous", "Dr. Nadir Saidi"}},
	},
}

// SeedAssistant inserts the demo patients of this node with 6-hourly vitals
// over their stay and their active medications.
func SeedAssistant(ctx context.Context, q *sqlc.Queries, env *Env, self string) error {
	home := env.id(self)
	for i, d := range demoPatients {
		id := env.IDs.New()
		dob, err := time.Parse("2006-01-02", d.dob)
		if err != nil {
			return fmt.Errorf("patient %s dob: %w", d.mrn, err)
		}
		admitted := env.daysAgo(d.admittedDays, 9)
		bed := d.bed
		nin := fmt.Sprintf("1%02d%015d", i, 4242+i) // synthetic
		if err := q.AssistantSeedPatient(ctx, sqlc.AssistantSeedPatientParams{
			ID: id, HomePeerID: home, Mrn: d.mrn, Nin: &nin, FirstName: d.first, LastName: d.last, Sex: d.sex, Dob: dob,
			BloodType: d.blood, Phone: "", Wilaya: d.wilaya, Allergies: nonNil(d.allergies), DepartmentID: d.dept, Ward: d.ward,
			Bed: &bed, Status: d.status, AdmittedAt: admitted, Reason: d.reason, DiagnosisCode: d.code, DiagnosisLabel: d.label,
			CreatedAt: admitted,
		}); err != nil {
			return fmt.Errorf("patient %s: %w", d.mrn, err)
		}
		readings := d.admittedDays * 4
		for _, v := range d.vitals {
			for r := readings; r >= 0; r-- { // r readings ago, every 6 hours
				at := env.now.Add(-time.Duration(r*6) * time.Hour)
				daysAgo := float64(r) / 4
				wobble := math.Sin(float64(r)*1.7+float64(i)) * 0.02 // ±2 %, deterministic
				x := (v.base - v.drift*daysAgo) * (1 + wobble)
				value := format(x, v.decimals)
				if v.second > 0 {
					value += "/" + format((v.second-v.drift*daysAgo/2)*(1+wobble), 0)
				}
				state := "normal"
				if v.critical(x) {
					state = "critical"
				} else if v.watch(x) {
					state = "watch"
				}
				if err := q.AssistantSeedVital(ctx, sqlc.AssistantSeedVitalParams{
					ID: env.IDs.New(), PatientID: id, Label: v.label, Value: value, Unit: v.unit, Range: v.rng, State: state, TakenAt: at,
				}); err != nil {
					return fmt.Errorf("patient %s vitals: %w", d.mrn, err)
				}
			}
		}
		for _, m := range d.meds {
			if err := q.AssistantSeedMedication(ctx, sqlc.AssistantSeedMedicationParams{
				ID: env.IDs.New(), PatientID: id, Name: m[0], Dose: m[1], Frequency: m[2], PrescribedBy: m[3], Since: admitted,
			}); err != nil {
				return fmt.Errorf("patient %s medications: %w", d.mrn, err)
			}
		}
	}
	return nil
}

func format(x float64, decimals int) string { return fmt.Sprintf("%.*f", decimals, x) }

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
