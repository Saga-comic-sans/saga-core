import { sharedKeys } from "@/shared/api/keys";

export const recordKeys = {
  all: ["record"] as const,
  detail: (id: string) => [...recordKeys.all, id] as const,
  files: (id: string) => [...recordKeys.detail(id), "files"] as const,
  presence: (id: string) => [...recordKeys.detail(id), "presence"] as const,
  patientLists: ["patients", "list"] as const,
  me: sharedKeys.me,
  staff: sharedKeys.staff,
  hospitals: sharedKeys.hospitals,
};
