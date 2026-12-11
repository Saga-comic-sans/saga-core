import { sharedKeys } from "@/shared/api/keys";
import type { PatientQuery } from "../types";

export const patientsKeys = {
  all: ["patients"] as const,
  lists: () => [...patientsKeys.all, "list"] as const,
  list: (query: PatientQuery) => [...patientsKeys.lists(), query] as const,
  columns: (dept: string) => [...patientsKeys.all, "columns", dept] as const,
  records: ["record"] as const,
  me: sharedKeys.me,
  staff: sharedKeys.staff,
};
