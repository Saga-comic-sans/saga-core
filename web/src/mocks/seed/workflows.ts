import { daysAgo, minutesAgo } from "../rng";
import type { FlowNode, NetworkRequest, Workflow } from "../types";

/** Default node layout for a workflow in the builder (React Flow coordinates). */
export function defaultNodes(): FlowNode[] {
  return [
    { id: "trigger", kind: "trigger", x: 0, y: 0 },
    { id: "executors", kind: "executors", x: 0, y: 220 },
    { id: "data", kind: "data", x: 300, y: 70 },
    { id: "resource", kind: "resource", x: 600, y: 0 },
    { id: "targets", kind: "targets", x: 600, y: 230 },
    { id: "danger", kind: "danger", x: 900, y: 110 },
    { id: "response", kind: "response", x: 900, y: 380 },
  ];
}

const W = (w: Omit<Workflow, "nodes" | "version" | "nearestFirst" | "maxResponders" | "escalateTo" | "notifySms" | "banner"> & Partial<Workflow>): Workflow => ({
  nearestFirst: true,
  maxResponders: 3,
  escalateTo: "Network coordinator",
  notifySms: true,
  banner: w.danger === "critical",
  version: 3,
  nodes: defaultNodes(),
  ...w,
});

export const workflows: Workflow[] = [
  W({
    id: "wf-014", code: "WF-014", title: "Blood transfer request", danger: "critical", resource: "Blood bank", resourceType: "blood", targets: "all",
    description: "Ask the network for blood products when local stock falls below the safety threshold.",
    roles: ["Head of blood bank", "On-call doctor"], responseMinutes: 10, escalate: true, status: "active", definedBy: "Dr. Sofiane Rahmani", updatedAt: daysAgo(3), runs: 18,
    fields: [
      { id: "mrn", label: "Patient MRN", type: "text", required: true },
      { id: "blood", label: "Blood type", type: "select", required: true, options: ["O−", "O+", "A−", "A+", "B−", "B+", "AB−", "AB+"] },
      { id: "units", label: "Units", type: "number", required: true },
      { id: "note", label: "Clinical note", type: "text", required: false },
    ],
  }),
  W({
    id: "wf-011", code: "WF-011", title: "ICU patient transfer", danger: "high", resource: "Beds", resourceType: "bed", targets: ["oran", "constantine", "tizi"],
    description: "Move a ventilated or unstable patient to a hospital with a free ICU bed.",
    roles: ["Intensivist", "On-call doctor", "Head nurse"], responseMinutes: 60, escalate: true, status: "active", definedBy: "Dr. Sofiane Rahmani", updatedAt: daysAgo(8), runs: 9,
    fields: [
      { id: "mrn", label: "Patient MRN", type: "text", required: true },
      { id: "support", label: "Support needed", type: "select", required: true, options: ["Ventilation", "Vasopressors", "Dialysis", "Monitoring only"] },
      { id: "note", label: "Handover summary", type: "text", required: true },
    ],
  }),
  W({
    id: "wf-009", code: "WF-009", title: "Ventilator loan", danger: "high", resource: "Equipment", resourceType: "equipment", targets: "all",
    description: "Borrow a ventilator from a hospital that has one idle.",
    roles: ["Biomedical engineer"], responseMinutes: 60, escalate: false, status: "active", definedBy: "Karim Meziane", updatedAt: daysAgo(29), runs: 4,
    fields: [
      { id: "model", label: "Model accepted", type: "select", required: false, options: ["Any", "Hamilton C3", "Dräger Evita"] },
      { id: "days", label: "Loan duration (days)", type: "number", required: true },
    ],
  }),
  W({
    id: "wf-007", code: "WF-007", title: "Second opinion on imaging", danger: "medium", resource: "Records", resourceType: "records", targets: ["oran", "constantine"],
    description: "Share a record read-only with a specialist at another hospital and get a written opinion.",
    roles: ["Attending physician"], responseMinutes: 240, escalate: false, status: "active", definedBy: "Dr. Yacine Haddad", updatedAt: daysAgo(70), runs: 23,
    fields: [
      { id: "mrn", label: "Patient MRN", type: "text", required: true },
      { id: "question", label: "Question for the specialist", type: "text", required: true },
    ],
  }),
  W({
    id: "wf-005", code: "WF-005", title: "Pharmacy stock exchange", danger: "low", resource: "Pharmacy", resourceType: "pharmacy", targets: "all",
    description: "Swap medicines that are close to expiry for ones another hospital has in excess.",
    roles: ["Pharmacist"], responseMinutes: 1440, escalate: false, status: "active", definedBy: "Amina Ferhat", updatedAt: daysAgo(84), runs: 6,
    fields: [
      { id: "drug", label: "Medicine", type: "text", required: true },
      { id: "qty", label: "Quantity", type: "number", required: true },
    ],
  }),
  W({
    id: "wf-003", code: "WF-003", title: "Mass casualty alert", danger: "critical", resource: "Staff", resourceType: "staff", targets: "all",
    description: "Warn every hospital in the network and ask for staff and beds after a major incident.",
    roles: ["Any doctor"], responseMinutes: 5, escalate: true, status: "active", definedBy: "Walid Mokrani", updatedAt: daysAgo(101), runs: 1,
    fields: [
      { id: "where", label: "Incident location", type: "text", required: true },
      { id: "victims", label: "Estimated victims", type: "number", required: true },
    ],
  }),
  W({
    id: "wf-016", code: "WF-016", title: "Maternal or newborn transfer", danger: "critical", resource: "Records", resourceType: "records", targets: ["oran", "constantine", "tizi", "setif"],
    description: "Send a pregnant woman (in utero transfer) or a newborn to a higher-level maternity or neonatal unit, with the shared transfer file.",
    roles: ["Midwife", "Attending physician"], responseMinutes: 10, escalate: true, status: "draft", definedBy: "Dr. Sofiane Rahmani", updatedAt: daysAgo(1), runs: 0,
    fields: [
      { id: "mrn", label: "Patient MRN", type: "text", required: true },
      { id: "who", label: "Transfer of", type: "select", required: true, options: ["Mother (in utero)", "Newborn"] },
      { id: "weeks", label: "Gestational age (weeks)", type: "number", required: true },
      { id: "reason", label: "Reason", type: "select", required: true, options: ["Pre-eclampsia", "Preterm labour", "Haemorrhage", "Neonatal distress", "Other"] },
      { id: "level", label: "Level of care needed", type: "select", required: true, options: ["Level 2", "Level 3"] },
      { id: "note", label: "Handover summary", type: "text", required: false },
    ],
  }),
  W({
    id: "wf-002", code: "WF-002", title: "Dialysis slot request", danger: "medium", resource: "Equipment", resourceType: "equipment", targets: ["tizi", "oran"],
    description: "Book a dialysis session for a patient at a nearby hospital.",
    roles: ["Nephrologist"], responseMinutes: 240, escalate: false, status: "archived", definedBy: "Dr. Yacine Haddad", updatedAt: daysAgo(160), runs: 12,
    fields: [{ id: "mrn", label: "Patient MRN", type: "text", required: true }],
  }),
];

export const requests: NetworkRequest[] = [
  {
    id: "rq-301", workflowId: "wf-014", title: "CHU Oran requests 4 units of O− packed red cells", detail: "Blood transfer request · patient MRN 0731-2290 · post-partum haemorrhage",
    danger: "critical", direction: "incoming", fromHospitalId: "oran", toHospitalIds: ["alger", "tizi", "constantine"], status: "pending",
    createdAt: minutesAgo(2), dueAt: minutesAgo(-8.7), values: { mrn: "0731-2290", blood: "O−", units: "4", note: "Post-partum haemorrhage, 2 units already transfused" },
  },
  {
    id: "rq-298", workflowId: "wf-011", title: "EPH Blida asks to transfer 1 ICU patient to Cardiology", detail: "ICU patient transfer · ventilated, stable · 18 min ago",
    danger: "high", direction: "incoming", fromHospitalId: "laghouat", toHospitalIds: ["alger"], status: "pending",
    createdAt: minutesAgo(18), dueAt: minutesAgo(-41), values: { mrn: "1188-0457", support: "Ventilation", note: "STEMI, stented, ventilated, stable" },
  },
  {
    id: "rq-297", workflowId: "wf-007", title: "Second opinion requested from CHU Constantine", detail: "Second opinion on imaging · MRN 0042-7781",
    danger: "medium", direction: "outgoing", fromHospitalId: "alger", toHospitalIds: ["constantine"], status: "accepted", responder: "Dr. Malek Boukhalfa",
    createdAt: daysAgo(1, 10), dueAt: daysAgo(1, 14), respondedAt: daysAgo(1, 12), values: { mrn: "0042-7781", question: "LAD lesion: stent or bypass?" },
  },
  {
    id: "rq-295", workflowId: "wf-009", title: "Ventilator loan to CHU Tlemcen", detail: "Ventilator loan · Hamilton C3 · 5 days",
    danger: "high", direction: "outgoing", fromHospitalId: "alger", toHospitalIds: ["tlemcen"], status: "fulfilled", responder: "Karim Meziane",
    createdAt: daysAgo(2, 9), dueAt: daysAgo(2, 10), respondedAt: daysAgo(2, 9), values: { model: "Hamilton C3", days: "5" },
  },
  {
    id: "rq-290", workflowId: "wf-014", title: "A+ red cells for CHU Sétif", detail: "Blood transfer request · 2 units",
    danger: "critical", direction: "incoming", fromHospitalId: "setif", toHospitalIds: ["alger"], status: "fulfilled", responder: "Leila Benali",
    createdAt: daysAgo(3, 22), dueAt: daysAgo(3, 22), respondedAt: daysAgo(3, 22), values: { blood: "A+", units: "2" },
  },
  {
    id: "rq-288", workflowId: "wf-005", title: "Enoxaparin exchange with CHU Oran", detail: "Pharmacy stock exchange · 60 doses",
    danger: "low", direction: "outgoing", fromHospitalId: "alger", toHospitalIds: ["oran"], status: "declined", responder: "Pharmacy, CHU Oran",
    createdAt: daysAgo(5, 11), dueAt: daysAgo(4, 11), respondedAt: daysAgo(5, 15), values: { drug: "Enoxaparin 4000 IU", qty: "60" },
  },
];
