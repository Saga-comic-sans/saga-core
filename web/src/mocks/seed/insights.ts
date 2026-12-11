import { daysAgo, minutesAgo } from "../rng";
import type { AuditEntry, DepartmentId, Notification } from "../types";

/** Department analytics. Cardiology is hand-tuned to the Figma screens; the
 *  others are scaled so switching departments visibly changes the data. */
const SCALE: Record<DepartmentId, number> = { cardiology: 1, emergency: 2.3, icu: 0.32, pediatrics: 0.7, maternity: 0.85, surgery: 0.9, oncology: 0.55 };

export interface Analytics {
  kpis: { admissions: number; admissionsDelta: number; occupancy: number; occupancyDelta: number; avgStay: number; avgStayDelta: number; requests: number; requestsIncoming: number };
  monthly: { month: string; thisYear: number; lastYear: number }[];
  wards: { ward: string; used: number; total: number }[];
  flow: { stage: string; count: number; wait?: string }[];
  stay: { bin: string; count: number }[];
  diagnoses: { code: string; label: string; count: number }[];
  funnel: { stage: string; count: number }[];
  byHospital: { hospitalId: string; sent: number; received: number }[];
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
const TY = [98, 101, 106, 111, 105, 100, 93, 88, 109, 117, 124, 132];
const LY = [92, 94, 97, 101, 98, 93, 88, 83, 100, 107, 112, 122];

const WARDS: Record<DepartmentId, [string, number, number][]> = {
  cardiology: [["ICU", 10, 10], ["Cardio A", 22, 24], ["Cardio B", 14, 18], ["Step-down", 9, 14], ["Day hospital", 4, 10]],
  emergency: [["Resus", 4, 4], ["ER bay", 19, 22], ["Observation", 11, 14]],
  icu: [["ICU", 10, 10], ["High dependency", 6, 8]],
  pediatrics: [["Peds A", 12, 18], ["Peds B", 10, 18]],
  maternity: [["Labour", 6, 8], ["Post-natal", 18, 24]],
  surgery: [["Surgery A", 16, 20], ["Surgery B", 12, 16], ["Recovery", 5, 8]],
  oncology: [["Onco ward", 14, 18], ["Day unit", 8, 12]],
};

const DIAG: Record<DepartmentId, [string, string, number][]> = {
  cardiology: [["I21.4", "NSTEMI", 182], ["I50.0", "Heart failure", 141], ["I48", "Atrial fibrillation", 97], ["I10", "Hypertension", 88], ["I20.0", "Unstable angina", 64]],
  emergency: [["R07.4", "Chest pain", 412], ["S06.0", "Concussion", 288], ["J18.9", "Pneumonia", 254], ["S72.0", "Hip fracture", 131], ["K35.8", "Appendicitis", 97]],
  icu: [["J96.0", "Respiratory failure", 61], ["A41.9", "Sepsis", 48], ["I46.9", "Cardiac arrest", 22], ["S06.5", "Subdural haematoma", 14]],
  pediatrics: [["J21.9", "Bronchiolitis", 133], ["A09", "Gastroenteritis", 101], ["J45.9", "Asthma", 76], ["E10.1", "Diabetic ketoacidosis", 18]],
  maternity: [["O80", "Normal delivery", 402], ["O82", "Caesarean section", 168], ["O14.1", "Pre-eclampsia", 39], ["O24.4", "Gestational diabetes", 31]],
  surgery: [["K80.2", "Gallstones", 152], ["K40.9", "Inguinal hernia", 134], ["M17.1", "Knee arthrosis", 71], ["K56.6", "Bowel obstruction", 44]],
  oncology: [["C50.9", "Breast cancer", 121], ["C34.9", "Lung cancer", 74], ["C18.9", "Colon cancer", 62], ["C91.0", "Acute leukaemia", 19]],
};

export function analyticsFor(dept: DepartmentId): Analytics {
  const k = SCALE[dept];
  const monthly = MONTHS.map((month, i) => ({ month, thisYear: Math.round(TY[i] * k), lastYear: Math.round(LY[i] * k) }));
  const admissions = monthly.reduce((s, m) => s + m.thisYear, 0);
  const last = monthly.reduce((s, m) => s + m.lastYear, 0);
  const wards = WARDS[dept].map(([ward, used, total]) => ({ ward, used, total }));
  const used = wards.reduce((s, w) => s + w.used, 0);
  const total = wards.reduce((s, w) => s + w.total, 0);
  const flowBase = [6, 4, 11, 7, 9];
  return {
    kpis: {
      admissions,
      admissionsDelta: Math.round(((admissions - last) / last) * 1000) / 10,
      occupancy: Math.round((used / total) * 100),
      occupancyDelta: 4,
      avgStay: dept === "emergency" ? 0.8 : dept === "icu" ? 6.2 : dept === "maternity" ? 2.9 : 4.6,
      avgStayDelta: -0.3,
      requests: Math.max(3, Math.round(37 * Math.min(1.4, k))),
      requestsIncoming: Math.max(1, Math.round(12 * Math.min(1.4, k))),
    },
    monthly,
    wards,
    flow: ["Waiting", "Triage", "In treatment", "Admitted", "Discharged"].map((stage, i) => ({ stage, count: Math.max(1, Math.round(flowBase[i] * (dept === "emergency" ? 2.4 : k))), wait: ["18 min", "7 min", "2 h 10", undefined, undefined][i] })),
    stay: [["1", 180], ["2", 260], ["3", 240], ["4", 190], ["5", 140], ["6", 100], ["7", 70], ["8–10", 60], ["11–14", 30], ["15+", 14]].map(([bin, c]) => ({ bin: bin as string, count: Math.round((c as number) * k) })),
    diagnoses: DIAG[dept].map(([code, label, count]) => ({ code, label, count })),
    funnel: [["Received", 37], ["Accepted", 29], ["Fulfilled", 24], ["Within SLA", 21]].map(([stage, c]) => ({ stage: stage as string, count: Math.max(1, Math.round((c as number) * Math.min(1.4, k))) })),
    byHospital: [["oran", 9, 5], ["constantine", 4, 5], ["laghouat", 5, 1], ["tizi", 2, 3], ["annaba", 1, 2]].map(([h, s, r]) => ({ hospitalId: h as string, sent: s as number, received: r as number })),
  };
}

export const notifications: Notification[] = [
  { id: "n1", kind: "request", title: "CHU Oran needs 4 units of O−", body: "Critical blood transfer request. Answer within 10 minutes.", at: minutesAgo(2), read: false, href: "/workflows" },
  { id: "n2", kind: "alert", title: "Blood bank below safety stock", body: "O− packed red cells: 8 units (threshold 10).", at: minutesAgo(20), read: false, href: "/resources" },
  { id: "n3", kind: "record", title: "Dr. Nadir Saidi commented on Amina Belkacem", body: "“Can we adjust the treatment tonight if the 18:00 ECG is clean?”", at: minutesAgo(9), read: false, href: "/patients/p-0042-7781" },
  { id: "n4", kind: "sync", title: "CHU Annaba went offline", body: "Last seen 3 h ago. Requests to it are queued and will sync when it is back.", at: minutesAgo(184), read: true, href: "/network" },
  { id: "n5", kind: "request", title: "CHU Constantine answered your request", body: "Second opinion on imaging for MRN 0042-7781 was accepted.", at: daysAgo(1, 12), read: true, href: "/workflows" },
  { id: "n6", kind: "system", title: "node-03 updated", body: "SAGA node 1.8.2 installed. Local data was migrated with no downtime.", at: daysAgo(2, 3), read: true },
];

export const audit: AuditEntry[] = [
  { id: "a1", actor: "Dr. Yacine Haddad", action: "edited", target: "Amina Belkacem · Current treatment", at: minutesAgo(12), node: "node-03" },
  { id: "a2", actor: "Dr. Nadir Saidi", action: "commented on", target: "Amina Belkacem · Clinical notes", at: minutesAgo(9), node: "node-03" },
  { id: "a3", actor: "Leila Benali", action: "updated stock of", target: "O− packed red cells", at: minutesAgo(20), node: "node-03" },
  { id: "a4", actor: "Dr. Sofiane Rahmani", action: "published", target: "Blood transfer request (WF-014 v3)", at: daysAgo(3, 11), node: "node-03" },
  { id: "a5", actor: "Walid Mokrani", action: "invited", target: "Rania Djebbar to Cardiology", at: daysAgo(4, 15), node: "node-03" },
  { id: "a6", actor: "Dr. Yacine Haddad", action: "shared", target: "Amina Belkacem with CHU Oran (read-only)", at: daysAgo(1, 16), node: "node-03" },
  { id: "a7", actor: "System", action: "synced", target: "312 records with 6 hospitals", at: daysAgo(1, 18), node: "node-03" },
  { id: "a8", actor: "Karim Meziane", action: "lent", target: "Ventilator · Hamilton C3 to CHU Tlemcen", at: daysAgo(2, 9), node: "node-03" },
  { id: "a9", actor: "Walid Mokrani", action: "changed role of", target: "Mehdi Khelifi to Resident", at: daysAgo(6, 10), node: "node-03" },
];
