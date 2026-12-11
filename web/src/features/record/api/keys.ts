import { sharedKeys } from "@/shared/api/keys";

export const recordKeys = {
  all: ["record"] as const,
  // ["record", id] is also invalidated by the patients feature when a list edit changes this patient.
  detail: (id: string) => [...recordKeys.all, id] as const,
  files: (id: string) => [...recordKeys.detail(id), "files"] as const,
  // The patient list (rows, counts) shows what record writes change.
  patientLists: ["patients", "list"] as const,
  // Shared with settings and patients.
  staff: sharedKeys.staff,
  hospitals: sharedKeys.hospitals,
};
