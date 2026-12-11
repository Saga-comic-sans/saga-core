import { createRng, daysAgo, minutesAgo } from "../rng";
import type { Column, DepartmentId, Medication, Patient, PatientStatus, Vital } from "../types";
import { staff } from "./network";

/** Built-in columns plus one custom field (CNAS no.) added by the department. */
export const defaultColumns: Column[] = [
  { id: "mrn", label: "MRN", type: "text", builtIn: true, visible: true },
  { id: "patient", label: "Patient", type: "text", builtIn: true, visible: true },
  { id: "ageSex", label: "Age · Sex", type: "text", builtIn: true, visible: true },
  { id: "blood", label: "Blood", type: "select", builtIn: true, visible: true },
  { id: "ward", label: "Ward · Bed", type: "text", builtIn: true, visible: true },
  { id: "attending", label: "Attending", type: "person", builtIn: true, visible: true },
  { id: "status", label: "Status", type: "select", builtIn: true, visible: true },
  { id: "allergies", label: "Allergies", type: "text", builtIn: true, visible: true },
  { id: "cnas", label: "CNAS no.", type: "number", builtIn: false, visible: true, shared: true, format: "## #### #### ##" },
];

const FIRST_F = ["Amina", "Lina", "Meriem", "Nour", "Sarah", "Imane", "Yasmine", "Rania", "Kenza", "Ines", "Selma", "Houria", "Fatima", "Khadidja", "Asma", "Zineb", "Lamia", "Wafa", "Nesrine", "Malika"];
const FIRST_M = ["Karim", "Rachid", "Omar", "Walid", "Yacine", "Sofiane", "Mehdi", "Amine", "Bilal", "Nassim", "Riad", "Hamza", "Ilyes", "Mourad", "Farid", "Salim", "Anis", "Djamel", "Khaled", "Lotfi"];
const LAST = ["Belkacem", "Mansouri", "Bouzid", "Ouali", "Ziani", "Bensalem", "Chergui", "Hamidi", "Benali", "Kaci", "Messaoudi", "Brahimi", "Boumediene", "Lounis", "Hadjadj", "Taleb", "Mebarki", "Saadi", "Amrani", "Guerroudj", "Djellouli", "Bouchareb", "Khaldi", "Mahdi", "Rezig", "Belaid", "Slimani", "Benyahia", "Ait Ahmed", "Zitouni"];
const WILAYAS = ["Alger", "Blida", "Boumerdès", "Tipaza", "Tizi Ouzou", "Médéa", "Bouira"];
const BLOOD: [string, number][] = [["O+", 36], ["A+", 30], ["B+", 14], ["AB+", 5], ["O−", 7], ["A−", 5], ["B−", 2], ["AB−", 1]];
const ALLERGIES = ["Penicillin", "Latex", "Aspirin", "Iodine", "Sulfa", "Ibuprofen", "Peanuts"];

const DX: Record<DepartmentId, [string, string, string][]> = {
  cardiology: [["I21.4", "NSTEMI", "chest pain"], ["I50.0", "Heart failure", "heart failure"], ["I48", "Atrial fibrillation", "arrhythmia"], ["I10", "Hypertension", "hypertension"], ["I20.0", "Unstable angina", "angina"], ["I21.0", "STEMI", "STEMI"]],
  emergency: [["S06.0", "Concussion", "head trauma"], ["R07.4", "Chest pain", "chest pain"], ["J18.9", "Pneumonia", "fever and cough"], ["S72.0", "Hip fracture", "fall"], ["K35.8", "Appendicitis", "abdominal pain"]],
  icu: [["J96.0", "Respiratory failure", "respiratory distress"], ["A41.9", "Sepsis", "sepsis"], ["I46.9", "Cardiac arrest", "post-arrest care"], ["S06.5", "Subdural haematoma", "head trauma"]],
  pediatrics: [["J21.9", "Bronchiolitis", "bronchiolitis"], ["A09", "Gastroenteritis", "dehydration"], ["J45.9", "Asthma", "asthma attack"], ["E10.1", "Diabetic ketoacidosis", "DKA"]],
  maternity: [["O80", "Normal delivery", "labour"], ["O14.1", "Pre-eclampsia", "pre-eclampsia"], ["O82", "Caesarean section", "planned C-section"], ["O24.4", "Gestational diabetes", "glucose monitoring"]],
  surgery: [["K80.2", "Gallstones", "cholecystectomy"], ["K40.9", "Inguinal hernia", "hernia repair"], ["M17.1", "Knee arthrosis", "knee replacement"], ["K56.6", "Bowel obstruction", "obstruction"]],
  oncology: [["C50.9", "Breast cancer", "chemotherapy cycle"], ["C34.9", "Lung cancer", "staging"], ["C18.9", "Colon cancer", "post-op follow-up"], ["C91.0", "Acute leukaemia", "induction"]],
};

const WARDS: Record<DepartmentId, string[]> = {
  cardiology: ["Cardio A", "Cardio B", "ICU"],
  emergency: ["ER bay", "Observation", "Resus"],
  icu: ["ICU"],
  pediatrics: ["Peds A", "Peds B"],
  maternity: ["Labour", "Post-natal"],
  surgery: ["Surgery A", "Surgery B", "Recovery"],
  oncology: ["Onco day unit", "Onco ward"],
};

const COUNTS: Record<DepartmentId, number> = { cardiology: 64, emergency: 42, icu: 18, pediatrics: 30, maternity: 26, surgery: 34, oncology: 28 };

const DOCTORS: Record<DepartmentId, string[]> = {
  cardiology: ["s-haddad", "s-rahmani", "s-saidi"],
  emergency: ["s-cherif", "s-hamdi"],
  icu: ["s-saidi"],
  pediatrics: ["s-boudiaf"],
  maternity: ["s-benmansour"],
  surgery: ["s-bensalah"],
  oncology: ["s-toumi"],
};

/** Named patients from the Figma screens, kept first so the demo matches the designs. */
const FEATURED: Partial<Patient>[] = [
  { mrn: "0042-7781", firstName: "Amina", lastName: "Belkacem", sex: "F", bloodType: "O−", ward: "Cardio B", bed: "12B", attendingId: "s-haddad", status: "admitted", allergies: ["Penicillin"], cnas: "16 8204 1132 47", reason: "chest pain" },
  { mrn: "0042-7790", firstName: "Karim", lastName: "Mansouri", sex: "M", bloodType: "A+", ward: "ICU", bed: "03", attendingId: "s-rahmani", status: "critical", allergies: [], cnas: "15 6619 0873 12", reason: "CABG, post-op day 2" },
  { mrn: "0042-7802", firstName: "Lina", lastName: "Bouzid", sex: "F", bloodType: "B+", ward: "Outpatient", bed: null, attendingId: "s-haddad", status: "outpatient", allergies: ["Latex"], cnas: "19 3301 4458 90", reason: "consultation" },
  { mrn: "0042-7815", firstName: "Rachid", lastName: "Ouali", sex: "M", bloodType: "AB−", ward: "Cardio B", bed: "07A", attendingId: "s-saidi", status: "observation", allergies: ["Aspirin"], cnas: "14 0127 5563 08", reason: "arrhythmia" },
  { mrn: "0042-7821", firstName: "Meriem", lastName: "Ziani", sex: "F", bloodType: "O+", ward: "Discharged", bed: null, attendingId: "s-rahmani", status: "discharged", allergies: [], cnas: "18 7742 0091 36", reason: "discharged" },
  { mrn: "0042-7836", firstName: "Nour", lastName: "Bensalem", sex: "F", bloodType: "A−", ward: "Cardio A", bed: "11", attendingId: "s-haddad", status: "admitted", allergies: [], cnas: "17 5520 3384 61", reason: "transferred from CHU Oran" },
  { mrn: "0042-7840", firstName: "Omar", lastName: "Chergui", sex: "M", bloodType: "O−", ward: "ICU", bed: "02", attendingId: "s-saidi", status: "critical", allergies: ["Iodine"], cnas: "13 9902 1176 25", reason: "STEMI" },
  { mrn: "0042-7857", firstName: "Sarah", lastName: "Hamidi", sex: "F", bloodType: "B−", ward: "Outpatient", bed: null, attendingId: "s-rahmani", status: "outpatient", allergies: [], cnas: "20 1146 8820 73", reason: "consultation" },
  { mrn: "0042-7863", firstName: "Walid", lastName: "Benali", sex: "M", bloodType: "A+", ward: "Cardio B", bed: "14", attendingId: "s-haddad", status: "admitted", allergies: ["Penicillin"], cnas: "16 4410 2297 54", reason: "heart failure" },
  { mrn: "0042-7871", firstName: "Imane", lastName: "Kaci", sex: "F", bloodType: "AB+", ward: "Cardio A", bed: "06", attendingId: "s-saidi", status: "transfer", allergies: ["Sulfa"], cnas: "15 8835 6602 19", reason: "awaiting transfer to EPH Blida" },
];

const AGES: Record<string, number> = { "0042-7781": 34, "0042-7790": 58, "0042-7802": 27, "0042-7815": 66, "0042-7821": 45, "0042-7836": 39, "0042-7840": 71, "0042-7857": 31, "0042-7863": 52, "0042-7871": 63 };

function vitalsFor(status: PatientStatus, r: ReturnType<typeof createRng>): Vital[] {
  const crit = status === "critical";
  const hr = crit ? r.int(104, 128) : r.int(62, 94);
  const sys = crit ? r.int(88, 100) : r.int(112, 138);
  const spo2 = crit ? r.int(88, 93) : r.int(95, 99);
  const temp = (crit ? 37.8 + r.next() * 1.1 : 36.4 + r.next() * 0.9).toFixed(1);
  return [
    { label: "Heart rate", value: String(hr), unit: "bpm", range: "60–100", state: hr > 100 ? (hr > 120 ? "critical" : "watch") : "normal" },
    { label: "Blood pressure", value: `${sys}/${r.int(64, 88)}`, unit: "mmHg", range: "90–140", state: sys < 95 ? "watch" : "normal" },
    { label: "SpO₂", value: String(spo2), unit: "%", range: "≥ 95", state: spo2 < 92 ? "critical" : spo2 < 95 ? "watch" : "normal" },
    { label: "Temperature", value: temp, unit: "°C", range: "36.1–37.5", state: +temp > 38 ? "watch" : "normal" },
  ];
}

const MEDS: Record<DepartmentId, Medication[]> = {
  cardiology: [
    { name: "Bisoprolol", dose: "2.5 mg", frequency: "Once daily", prescribedBy: "Dr. Haddad", since: "2 Dec" },
    { name: "Aspirin", dose: "100 mg", frequency: "Once daily", prescribedBy: "Dr. Haddad", since: "2 Dec" },
    { name: "Atorvastatin", dose: "40 mg", frequency: "At night", prescribedBy: "Dr. Saidi", since: "3 Dec" },
    { name: "Enoxaparin", dose: "4000 IU", frequency: "SC every 12 h", prescribedBy: "Dr. Saidi", since: "3 Dec" },
  ],
  emergency: [{ name: "Paracetamol", dose: "1 g", frequency: "Every 6 h", prescribedBy: "Dr. Cherif", since: "Today" }],
  icu: [
    { name: "Noradrenaline", dose: "0.1 µg/kg/min", frequency: "Continuous", prescribedBy: "Dr. Saidi", since: "Yesterday" },
    { name: "Propofol", dose: "2 mg/kg/h", frequency: "Continuous", prescribedBy: "Dr. Saidi", since: "Yesterday" },
  ],
  pediatrics: [{ name: "Salbutamol", dose: "2.5 mg", frequency: "Nebulised every 4 h", prescribedBy: "Dr. Boudiaf", since: "Today" }],
  maternity: [{ name: "Oxytocin", dose: "5 IU", frequency: "Once", prescribedBy: "Dr. Benmansour", since: "Today" }],
  surgery: [{ name: "Cefazolin", dose: "2 g", frequency: "Every 8 h", prescribedBy: "Dr. Bensalah", since: "Yesterday" }],
  oncology: [{ name: "Ondansetron", dose: "8 mg", frequency: "Every 12 h", prescribedBy: "Dr. Toumi", since: "Cycle 3" }],
};

function recordHtml(p: Patient, doctor: string) {
  const meds = p.medications.map((m) => `<tr><td>${m.name}</td><td>${m.dose}</td><td>${m.frequency}</td><td>${m.prescribedBy} · ${m.since}</td></tr>`).join("");
  return [
    `<h3>Clinical notes · 10 Dec 2026</h3>`,
    `<p>${p.status === "critical" ? "Haemodynamically unstable overnight, on vasopressor support. Lactate 3.1 mmol/L." : "Stable overnight. Pain-free since day 2, mobilising with assistance."} Reviewed on the morning round by ${doctor}.</p>`,
    `<p>Plan: repeat ECG at 18:00, then titrate treatment according to the result.</p>`,
    `<h3>Reason for admission</h3>`,
    `<p>${p.diagnosis.label} (${p.diagnosis.code}). Admitted for ${p.reason}. ${p.allergies.length ? `Known allergy: ${p.allergies.join(", ")}.` : "No known allergies."}</p>`,
    `<h3>Current treatment</h3>`,
    `<table><tbody><tr><th>Medication</th><th>Dose</th><th>Frequency</th><th>Prescribed</th></tr>${meds}</tbody></table>`,
    `<h3>History</h3>`,
    `<ul><li>Hypertension, treated since 2019</li><li>Non-smoker</li><li>No previous surgery</li></ul>`,
  ].join("");
}

export function seedPatients(): Patient[] {
  const r = createRng(20261211);
  const out: Patient[] = [];
  let seq = 7900;
  for (const [dept, count] of Object.entries(COUNTS) as [DepartmentId, number][]) {
    for (let i = 0; i < count; i++) {
      const featured = dept === "cardiology" ? FEATURED[i] : undefined;
      const sex = (featured?.sex ?? (r.chance(0.5) ? "F" : "M")) as "F" | "M";
      const firstName = featured?.firstName ?? r.pick(sex === "F" ? FIRST_F : FIRST_M);
      const lastName = featured?.lastName ?? r.pick(LAST);
      const age = featured ? AGES[featured.mrn!] : dept === "pediatrics" ? r.int(1, 15) : dept === "maternity" ? r.int(19, 41) : r.int(18, 88);
      const status: PatientStatus =
        (featured?.status as PatientStatus) ??
        r.weighted<PatientStatus>(dept === "icu" ? [["critical", 5], ["admitted", 8], ["observation", 3], ["transfer", 1]] : [["admitted", 26], ["outpatient", 30], ["observation", 6], ["discharged", 14], ["critical", 3], ["transfer", 2]]);
      const dx = r.pick(DX[dept]);
      const wards = WARDS[dept];
      const ward = featured?.ward ?? (status === "outpatient" ? "Outpatient" : status === "discharged" ? "Discharged" : r.pick(wards));
      const bed = featured ? featured.bed ?? null : status === "outpatient" || status === "discharged" ? null : `${r.int(1, 24).toString().padStart(2, "0")}${r.chance(0.3) ? r.pick(["A", "B"]) : ""}`;
      const attendingId = featured?.attendingId ?? r.pick(DOCTORS[dept]);
      const doctor = staff.find((s) => s.id === attendingId)!.name;
      const dob = new Date(2026 - age, r.int(0, 11), r.int(1, 28)).toISOString().slice(0, 10);
      const admittedDays = status === "outpatient" ? r.int(0, 3) : r.int(0, 12);
      const p: Patient = {
        id: `p-${featured?.mrn ?? `00${42 + Object.keys(COUNTS).indexOf(dept)}-${seq}`}`,
        mrn: featured?.mrn ?? `00${42 + Object.keys(COUNTS).indexOf(dept)}-${seq++}`,
        firstName,
        lastName,
        sex,
        dob,
        bloodType: featured?.bloodType ?? r.weighted(BLOOD),
        departmentId: dept,
        ward,
        bed,
        attendingId,
        status,
        allergies: featured?.allergies ?? (r.chance(0.28) ? [r.pick(ALLERGIES)] : []),
        cnas: featured?.cnas ?? `${r.int(10, 21)} ${r.int(1000, 9999)} ${r.int(1000, 9999)} ${String(r.int(0, 99)).padStart(2, "0")}`,
        phone: `+213 ${r.pick(["5", "6", "7"])}${r.int(10, 99)} ${r.int(10, 99)} ${r.int(10, 99)} ${r.int(10, 99)}`,
        wilaya: r.pick(WILAYAS),
        admittedAt: daysAgo(admittedDays, r.int(7, 22)),
        reason: featured?.reason ?? dx[2],
        diagnosis: { code: dx[0], label: dx[1] },
        custom: { cnas: featured?.cnas ?? null },
        vitals: [],
        medications: MEDS[dept].slice(0, status === "outpatient" ? 1 : MEDS[dept].length),
        recordHtml: "",
        events: [],
        comments: [],
        versions: [],
        sharedWith: featured?.mrn === "0042-7781" ? ["oran"] : r.chance(0.12) ? [r.pick(["oran", "constantine", "tizi"])] : [],
        updatedAt: minutesAgo(r.int(1, 60 * 30)),
      };
      p.custom.cnas = p.cnas;
      p.vitals = vitalsFor(status, r);
      p.recordHtml = recordHtml(p, doctor);
      p.events = [
        { id: `${p.id}-e1`, at: minutesAgo(0), actor: "Dr. Nadir Saidi", kind: "edit", text: "is editing Clinical notes", meta: "Live on this node" },
        { id: `${p.id}-e2`, at: minutesAgo(12), actor: doctor, kind: "edit", text: `changed ${p.medications[0]?.name ?? "treatment"} dose`, meta: "Current treatment" },
        { id: `${p.id}-e3`, at: minutesAgo(64), actor: "Biochemistry", kind: "lab", text: "Lab result received: Troponin I 0.04 ng/mL", meta: "Lab · auto-imported" },
        ...(p.sharedWith.length ? [{ id: `${p.id}-e4`, at: daysAgo(1, 16), actor: doctor, kind: "share" as const, text: `Record shared read-only with CHU ${p.sharedWith[0] === "oran" ? "Oran" : p.sharedWith[0] === "tizi" ? "Tizi Ouzou" : "Constantine"} for a second opinion`, meta: "Expires in 6 days" }] : []),
        { id: `${p.id}-e5`, at: daysAgo(1, 18), actor: "node-03", kind: "sync", text: "Synced to 3 hospitals in the network", meta: "Yesterday 18:40" },
        { id: `${p.id}-e6`, at: p.admittedAt, actor: doctor, kind: "admit", text: `Admitted to ${ward}${bed ? ` · bed ${bed}` : ""}`, meta: dx[1] },
      ];
      p.comments = i % 3 === 0 ? [{ id: `${p.id}-c1`, author: "Dr. Nadir Saidi", at: minutesAgo(9), section: "Clinical notes", body: `@${doctor.replace("Dr. ", "Dr. ")} can we adjust the treatment tonight if the 18:00 ECG is clean?`, replies: [] }] : [];
      p.versions = [
        { id: `${p.id}-v14`, label: "v14 · live", at: minutesAgo(0), author: "Dr. Nadir Saidi", summary: "Editing clinical notes" },
        { id: `${p.id}-v13`, label: "v13", at: minutesAgo(12), author: doctor, summary: "Treatment updated" },
        { id: `${p.id}-v12`, label: "v12", at: daysAgo(1, 18), author: doctor, summary: "Morning round notes" },
        { id: `${p.id}-v11`, label: "v11", at: p.admittedAt, author: doctor, summary: "Admission note" },
      ];
      out.push(p);
    }
  }
  return out;
}
