import type { Department, Hospital, Staff, CurrentUser } from "../types";

/** The hospitals in the SAGA network. CHU Alger is this node (node-03). */
export const hospitals: Hospital[] = [
  { id: "alger", node: "node-03", name: "CHU Alger", city: "Alger", wilaya: "Alger", lat: 36.75, lng: 3.06, status: "local", lastSyncMin: 0, beds: { free: 12, total: 64 }, oNegUnits: 8, ventilators: 3, sharedResources: 5, sharedWorkflows: 7, departments: 7 },
  { id: "oran", node: "node-07", name: "CHU Oran", city: "Oran", wilaya: "Oran", lat: 35.7, lng: -0.63, status: "online", latencyMs: 42, lastSyncMin: 1, beds: { free: 18, total: 88 }, oNegUnits: 12, ventilators: 4, sharedResources: 9, sharedWorkflows: 3, departments: 9 },
  { id: "tizi", node: "node-05", name: "CHU Tizi Ouzou", city: "Tizi Ouzou", wilaya: "Tizi Ouzou", lat: 36.71, lng: 4.05, status: "online", latencyMs: 28, lastSyncMin: 1, beds: { free: 9, total: 52 }, oNegUnits: 5, ventilators: 2, sharedResources: 4, sharedWorkflows: 3, departments: 6 },
  { id: "constantine", node: "node-11", name: "CHU Constantine", city: "Constantine", wilaya: "Constantine", lat: 36.37, lng: 6.61, status: "online", latencyMs: 61, lastSyncMin: 2, beds: { free: 21, total: 96 }, oNegUnits: 14, ventilators: 6, sharedResources: 11, sharedWorkflows: 4, departments: 10 },
  { id: "tlemcen", node: "node-09", name: "CHU Tlemcen", city: "Tlemcen", wilaya: "Tlemcen", lat: 34.88, lng: -1.32, status: "online", latencyMs: 57, lastSyncMin: 3, beds: { free: 7, total: 48 }, oNegUnits: 6, ventilators: 2, sharedResources: 3, sharedWorkflows: 2, departments: 6 },
  { id: "laghouat", node: "node-14", name: "EPH Laghouat", city: "Laghouat", wilaya: "Laghouat", lat: 33.8, lng: 2.87, status: "online", latencyMs: 88, lastSyncMin: 4, beds: { free: 5, total: 30 }, oNegUnits: 3, ventilators: 1, sharedResources: 2, sharedWorkflows: 2, departments: 4 },
  { id: "setif", node: "node-12", name: "CHU Sétif", city: "Sétif", wilaya: "Sétif", lat: 36.19, lng: 5.41, status: "syncing", latencyMs: 73, lastSyncMin: 6, syncProgress: 64, beds: { free: 11, total: 70 }, oNegUnits: 9, ventilators: 3, sharedResources: 6, sharedWorkflows: 3, departments: 8 },
  { id: "annaba", node: "node-16", name: "CHU Annaba", city: "Annaba", wilaya: "Annaba", lat: 36.9, lng: 7.77, status: "offline", lastSyncMin: 184, beds: { free: 0, total: 58 }, oNegUnits: 0, ventilators: 0, sharedResources: 0, sharedWorkflows: 2, departments: 7 },
];

export const departments: Department[] = [
  { id: "cardiology", name: "Cardiology", head: "Dr. Yacine Haddad", beds: 64, floor: "Building B · floor 2" },
  { id: "emergency", name: "Emergency", head: "Dr. Lamia Cherif", beds: 40, floor: "Building A · ground floor" },
  { id: "icu", name: "Intensive care", head: "Dr. Nadir Saidi", beds: 18, floor: "Building A · floor 3" },
  { id: "pediatrics", name: "Pediatrics", head: "Dr. Selma Boudiaf", beds: 36, floor: "Building C · floor 1" },
  { id: "maternity", name: "Maternity", head: "Dr. Houda Benmansour", beds: 32, floor: "Building C · floor 2" },
  { id: "surgery", name: "Surgery", head: "Dr. Karim Bensalah", beds: 44, floor: "Building B · floor 3" },
  { id: "oncology", name: "Oncology", head: "Dr. Amel Toumi", beds: 30, floor: "Building D · floor 1" },
];

const S = (id: string, name: string, role: Staff["role"], departmentId: Staff["departmentId"], shift: Staff["shift"], lastActiveMin: number, admin?: boolean): Staff => ({
  id,
  name,
  role,
  departmentId,
  shift,
  lastActiveMin,
  admin,
  email: `${name.replace(/^Dr\.\s*/, "").toLowerCase().replace(/[^a-z]+/g, ".").replace(/^\.|\.$/g, "")}@chu-alger.dz`,
  phone: `+213 5${(id.charCodeAt(1) * 7919) % 10}${(id.length * 13) % 10} ${String((id.charCodeAt(2) * 104729) % 100).padStart(2, "0")} ${String((id.charCodeAt(1) * 31) % 100).padStart(2, "0")} ${String((id.length * 37) % 100).padStart(2, "0")}`,
});

export const staff: Staff[] = [
  S("s-haddad", "Dr. Yacine Haddad", "Attending physician", "cardiology", "on-shift", 0, true),
  S("s-rahmani", "Dr. Sofiane Rahmani", "Attending physician", "cardiology", "on-shift", 4, true),
  S("s-saidi", "Dr. Nadir Saidi", "Attending physician", "icu", "on-shift", 2),
  S("s-meziane", "Karim Meziane", "Biomedical engineer", "icu", "on-call", 35),
  S("s-ferhat", "Amina Ferhat", "Pharmacist", "cardiology", "on-shift", 12),
  S("s-ouali", "Samira Ouali", "Head nurse", "cardiology", "on-shift", 1),
  S("s-djebbar", "Rania Djebbar", "Nurse", "cardiology", "on-shift", 6),
  S("s-khelifi", "Mehdi Khelifi", "Resident", "cardiology", "on-shift", 9),
  S("s-benali", "Leila Benali", "Head of blood bank", "emergency", "on-call", 22),
  S("s-cherif", "Dr. Lamia Cherif", "Attending physician", "emergency", "on-shift", 3),
  S("s-boudiaf", "Dr. Selma Boudiaf", "Attending physician", "pediatrics", "off", 640),
  S("s-benmansour", "Dr. Houda Benmansour", "Attending physician", "maternity", "on-shift", 15),
  S("s-bensalah", "Dr. Karim Bensalah", "Attending physician", "surgery", "on-call", 48),
  S("s-toumi", "Dr. Amel Toumi", "Attending physician", "oncology", "on-shift", 7),
  S("s-mokrani", "Walid Mokrani", "Administrator", "cardiology", "on-shift", 26, true),
  S("s-zerrouki", "Imane Zerrouki", "Nurse", "icu", "on-shift", 5),
  S("s-hamdi", "Dr. Riad Hamdi", "Resident", "emergency", "on-shift", 11),
  S("s-larbi", "Nesrine Larbi", "Nurse", "pediatrics", "off", 900),
];

export const currentUser: CurrentUser = {
  ...staff[0],
  title: "Head of Cardiology · Network admin",
  locale: "en",
};
