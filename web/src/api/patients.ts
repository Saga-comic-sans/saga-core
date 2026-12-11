import { commit, db, logAudit } from "@/mocks/db";
import type { Column, CustomValue, DepartmentId, Patient, PatientStatus } from "@/mocks/types";
import { NotFoundError, respond } from "./util";

export type PatientTab = "all" | PatientStatus;

export interface PatientQuery {
  dept: DepartmentId;
  tab?: PatientTab;
  q?: string;
  ward?: string;
  status?: string;
  attending?: string;
  page?: number;
  pageSize?: number;
  sort?: "name" | "mrn" | "age" | "ward" | "status" | "attending";
  dir?: "asc" | "desc";
}

export interface PatientPage {
  rows: Patient[];
  total: number;
  counts: Record<PatientTab, number>;
  wards: string[];
  attendings: { id: string; name: string }[];
}

export const fullName = (p: Pick<Patient, "firstName" | "lastName">) => `${p.firstName} ${p.lastName}`;

export function ageOf(dob: string) {
  const d = new Date(dob);
  const now = new Date();
  let a = now.getFullYear() - d.getFullYear();
  if (now < new Date(now.getFullYear(), d.getMonth(), d.getDate())) a--;
  return a;
}

const match = (p: Patient, q: string) => {
  const s = q.toLowerCase().trim();
  if (!s) return true;
  return [fullName(p), p.mrn, p.cnas, p.ward, p.diagnosis.label].some((v) => v.toLowerCase().includes(s));
};

export function listPatients(query: PatientQuery): Promise<PatientPage> {
  return respond(() => {
    const { dept, tab = "all", q = "", ward, attending, page = 1, pageSize = 10 } = query;
    const inDept = db.patients.filter((p) => p.departmentId === dept);
    const searched = inDept.filter((p) => match(p, q) && (!ward || p.ward === ward) && (!attending || p.attendingId === attending));
    const counts = { all: searched.length } as Record<PatientTab, number>;
    for (const s of ["admitted", "critical", "observation", "outpatient", "discharged", "transfer"] as PatientStatus[]) counts[s] = searched.filter((p) => p.status === s).length;
    const filtered = tab === "all" ? searched : searched.filter((p) => p.status === tab);
    // Default order: the patients shown in the Figma screens first, then by last update.
    const featured = (p: Patient) => /^0042-7[78]\d\d$/.test(p.mrn);
    const key: Record<NonNullable<PatientQuery["sort"]>, (p: Patient) => string | number> = {
      name: (p) => `${p.lastName} ${p.firstName}`,
      mrn: (p) => p.mrn,
      age: (p) => ageOf(p.dob),
      ward: (p) => `${p.ward} ${p.bed ?? ""}`,
      status: (p) => p.status,
      attending: (p) => db.staff.find((s) => s.id === p.attendingId)?.name ?? "",
    };
    const { sort, dir = "asc" } = query;
    const sorted = sort
      ? [...filtered].sort((a, b) => {
          const x = key[sort](a), y = key[sort](b);
          const c = typeof x === "number" && typeof y === "number" ? x - y : String(x).localeCompare(String(y));
          return dir === "asc" ? c : -c;
        })
      : [...filtered].sort((a, b) => Number(featured(b)) - Number(featured(a)) || (featured(a) ? a.mrn.localeCompare(b.mrn) : b.updatedAt.localeCompare(a.updatedAt)));
    return {
      rows: sorted.slice((page - 1) * pageSize, page * pageSize),
      total: filtered.length,
      counts,
      wards: [...new Set(inDept.map((p) => p.ward))].sort(),
      attendings: [...new Set(inDept.map((p) => p.attendingId))].map((id) => ({ id, name: db.staff.find((s) => s.id === id)?.name ?? id })),
    };
  });
}

export function getPatient(id: string): Promise<Patient> {
  return respond(() => {
    const p = db.patients.find((x) => x.id === id);
    if (!p) throw new NotFoundError("Patient");
    return p;
  }, 350, 800);
}

export type PatientPatch = Partial<Pick<Patient, "ward" | "bed" | "status" | "bloodType" | "attendingId" | "allergies" | "cnas" | "reason">> & { custom?: Record<string, CustomValue> };

export function updatePatient(id: string, patch: PatientPatch): Promise<Patient> {
  return respond(() => {
    const p = db.patients.find((x) => x.id === id);
    if (!p) throw new NotFoundError("Patient");
    const { custom, ...rest } = patch;
    Object.assign(p, rest);
    if (custom) p.custom = { ...p.custom, ...custom };
    if (patch.cnas !== undefined) p.custom.cnas = patch.cnas;
    p.updatedAt = new Date().toISOString();
    logAudit("edited", `${fullName(p)} · ${Object.keys(patch).join(", ")}`);
    commit();
    return p;
  }, 200, 450);
}

export interface NewPatient {
  firstName: string;
  lastName: string;
  sex: "F" | "M";
  dob: string;
  bloodType: string;
  ward: string;
  bed: string;
  attendingId: string;
  reason: string;
  allergies: string[];
  cnas: string;
  departmentId: DepartmentId;
}

function insertPatient(input: NewPatient): Patient {
  const n = db.patients.filter((p) => p.departmentId === input.departmentId).length + 8000;
  const doctor = db.staff.find((s) => s.id === input.attendingId)?.name ?? db.user.name;
  const now = new Date().toISOString();
  const p: Patient = {
    id: `p-new-${Date.now()}-${n}`,
    mrn: `0042-${n}`,
    firstName: input.firstName.trim(),
    lastName: input.lastName.trim(),
    sex: input.sex,
    dob: input.dob,
    bloodType: input.bloodType,
    departmentId: input.departmentId,
    ward: input.ward,
    bed: input.bed || null,
    attendingId: input.attendingId,
    status: "admitted",
    allergies: input.allergies,
    cnas: input.cnas,
    phone: "",
    wilaya: "Alger",
    admittedAt: now,
    reason: input.reason,
    diagnosis: { code: "—", label: "Pending diagnosis" },
    custom: { cnas: input.cnas },
    vitals: [],
    medications: [],
    recordHtml: `<h3>Admission note</h3><p>Admitted to ${input.ward}${input.bed ? ` · bed ${input.bed}` : ""} for ${input.reason}. ${input.allergies.length ? `Known allergy: ${input.allergies.join(", ")}.` : "No known allergies."}</p>`,
    events: [{ id: `e-${Date.now()}`, at: now, actor: doctor, kind: "admit", text: `Admitted to ${input.ward}`, meta: "Created on node-03" }],
    comments: [],
    versions: [{ id: `v-${Date.now()}`, label: "v1 · live", at: now, author: db.user.name, summary: "Admission note" }],
    sharedWith: [],
    updatedAt: now,
  };
  db.patients.unshift(p);
  logAudit("admitted", `${fullName(p)} to ${input.ward}`);
  commit();
  return p;
}

export function createPatient(input: NewPatient): Promise<Patient> {
  return respond(() => insertPatient(input), 450, 900);
}

/** Bulk admission from a CSV import. All rows land in one go, like a single node transaction. */
export function importPatients(rows: NewPatient[]): Promise<Patient[]> {
  return respond(() => rows.map(insertPatient), 900, 1600);
}

export function saveRecord(id: string, html: string): Promise<{ savedAt: string; version: string }> {
  return respond(() => {
    const p = db.patients.find((x) => x.id === id);
    if (!p) throw new NotFoundError("Patient");
    p.recordHtml = html;
    p.updatedAt = new Date().toISOString();
    const n = p.versions.length + 11;
    p.versions[0] = { ...p.versions[0], label: `v${n}`, summary: p.versions[0].summary };
    p.versions.unshift({ id: `v-${Date.now()}`, label: `v${n + 1} · live`, at: p.updatedAt, author: db.user.name, summary: "Edited the record" });
    p.events.unshift({ id: `e-${Date.now()}`, at: p.updatedAt, actor: db.user.name, kind: "edit", text: "edited the medical record", meta: "Saved on node-03" });
    commit();
    return { savedAt: p.updatedAt, version: `v${n + 1}` };
  }, 250, 500);
}

export function addComment(id: string, body: string, section = "Clinical notes") {
  return respond(() => {
    const p = db.patients.find((x) => x.id === id);
    if (!p) throw new NotFoundError("Patient");
    const c = { id: `c-${Date.now()}`, author: db.user.name, at: new Date().toISOString(), body, section, replies: [] };
    p.comments.unshift(c);
    p.events.unshift({ id: `e-${Date.now()}`, at: c.at, actor: db.user.name, kind: "comment", text: `commented on ${section}`, meta: body.slice(0, 60) });
    commit();
    return c;
  }, 200, 400);
}

export function shareRecord(id: string, hospitalId: string) {
  return respond(() => {
    const p = db.patients.find((x) => x.id === id);
    if (!p) throw new NotFoundError("Patient");
    if (!p.sharedWith.includes(hospitalId)) p.sharedWith.push(hospitalId);
    const h = db.hospitals.find((x) => x.id === hospitalId);
    p.events.unshift({ id: `e-${Date.now()}`, at: new Date().toISOString(), actor: db.user.name, kind: "share", text: `Record shared read-only with ${h?.name ?? hospitalId}`, meta: "Expires in 7 days" });
    logAudit("shared", `${fullName(p)} with ${h?.name}`);
    commit();
    return p;
  }, 400, 800);
}

export function getColumns(dept: DepartmentId): Promise<Column[]> {
  return respond(() => db.columns[dept], 150, 300);
}

export function addColumn(dept: DepartmentId, column: Omit<Column, "id" | "builtIn" | "visible">): Promise<Column> {
  return respond(() => {
    const id = column.label.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "") || `col-${Date.now()}`;
    const col: Column = { ...column, id: db.columns[dept].some((c) => c.id === id) ? `${id}-${Date.now() % 1000}` : id, builtIn: false, visible: true };
    db.columns[dept].push(col);
    for (const p of db.patients) if (p.departmentId === dept && !(col.id in p.custom)) p.custom[col.id] = null;
    logAudit("added column", `${col.label} (${col.type}) to the ${dept} patient schema`);
    commit();
    return col;
  }, 300, 600);
}

export function updateColumn(dept: DepartmentId, id: string, patch: Partial<Column>): Promise<Column> {
  return respond(() => {
    const c = db.columns[dept].find((x) => x.id === id);
    if (!c) throw new NotFoundError("Column");
    Object.assign(c, patch);
    commit();
    return c;
  }, 120, 250);
}

export function removeColumn(dept: DepartmentId, id: string): Promise<void> {
  return respond(() => {
    db.columns[dept] = db.columns[dept].filter((c) => c.id !== id || c.builtIn);
    commit();
  }, 200, 400);
}
