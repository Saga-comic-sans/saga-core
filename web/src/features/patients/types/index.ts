import type { components } from "@/shared/api/schema.gen";

type S = components["schemas"];
export type PatientSummary = S["PatientSummary"];
export type PatientPatch = S["PatientPatch"];
export type NewPatient = S["NewPatient"];
export type PatientStatus = S["PatientStatus"];
export type PatientTab = S["PatientTab"];
export type Column = S["Column"];
export type ColumnType = S["ColumnType"];
export type NewColumn = S["NewColumn"];
export type ColumnPatch = S["ColumnPatch"];
export type Staff = S["Staff"];
export type CurrentUser = S["CurrentUser"];

export const PATIENT_SORTS = ["name", "mrn", "age", "ward", "status", "attending"] as const;
export type PatientSort = (typeof PATIENT_SORTS)[number];
export type SortDir = "asc" | "desc";

/** Tabs of the list; `transfer` patients show under All. */
export const PATIENT_TABS = ["all", "admitted", "critical", "observation", "outpatient", "discharged"] as const satisfies readonly PatientTab[];

/** View state of the patient list, kept in the URL (`?tab=critical&q=0042`). */
export interface PatientsSearch {
  tab?: PatientTab;
  q?: string;
  ward?: string;
  attending?: string;
  page?: number;
  sort?: PatientSort;
  dir?: SortDir;
  /** Opens the admission dialog (the shell's "New patient" links here). */
  new?: 1;
}

export interface PatientQuery extends Omit<PatientsSearch, "new"> {
  dept: string;
  pageSize: number;
}

export interface PatientPage {
  rows: PatientSummary[];
  total: number;
  counts: Partial<Record<PatientTab, number>>;
  wards: string[];
  attendings: { id: string; name: string }[];
  pageCount: number;
}
