import type { StatusTone } from "@/components/ui/badges";
import { PATIENT_SORTS, PATIENT_TABS, type PatientSort, type PatientStatus, type PatientQuery, type PatientTab, type PatientsSearch } from "../types";

export const STATUS: Record<PatientStatus, { label: string; tone: StatusTone }> = {
  admitted: { label: "Admitted", tone: "good" },
  critical: { label: "Critical", tone: "critical" },
  observation: { label: "Observation", tone: "attention" },
  outpatient: { label: "Outpatient", tone: "neutral" },
  discharged: { label: "Discharged", tone: "neutral" },
  transfer: { label: "Transfer", tone: "attention" },
};

export const STATUS_ORDER: PatientStatus[] = ["admitted", "critical", "observation", "outpatient", "transfer", "discharged"];
export const BLOOD_TYPES = ["O−", "O+", "A−", "A+", "B−", "B+", "AB−", "AB+"];

export const WARDS: Record<string, string[]> = {
  cardiology: ["Cardio A", "Cardio B", "ICU", "Step-down"],
  emergency: ["ER bay", "Observation", "Resus"],
  icu: ["ICU"],
  pediatrics: ["Peds A", "Peds B"],
  maternity: ["Labour", "Post-natal"],
  surgery: ["Surgery A", "Surgery B", "Recovery"],
  oncology: ["Onco day unit", "Onco ward"],
};
export const wardsOf = (dept: string): string[] => WARDS[dept] ?? [];

export const PAGE_SIZE = 10;

const text = (v: unknown) => (typeof v === "string" && v.trim() ? v : undefined);

export function parsePatientsSearch(s: Record<string, unknown>): PatientsSearch {
  const tab = PATIENT_TABS.includes(s.tab as (typeof PATIENT_TABS)[number]) ? (s.tab as PatientTab) : undefined;
  const sort = PATIENT_SORTS.includes(s.sort as PatientSort) ? (s.sort as PatientSort) : undefined;
  const q = typeof s.q === "number" ? String(s.q) : text(s.q);
  const page = Number(s.page);
  return {
    ...(tab && tab !== "all" && { tab }),
    ...(q && { q }),
    ...(text(s.ward) && { ward: text(s.ward) }),
    ...(text(s.attending) && { attending: text(s.attending) }),
    ...(Number.isInteger(page) && page > 1 && { page }),
    ...(sort && { sort }),
    ...(sort && s.dir === "desc" && { dir: "desc" as const }),
    ...(s.new ? { new: 1 as const } : {}),
  };
}

export function toPatientQuery(dept: string, { new: _new, ...search }: PatientsSearch): PatientQuery {
  return { ...search, dept, pageSize: PAGE_SIZE };
}
