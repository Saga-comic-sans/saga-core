import { sharedKeys } from "@/shared/api/keys";

export const settingsKeys = {
  all: ["settings"] as const,
  node: () => [...settingsKeys.all, "node"] as const,
  staff: () => [...settingsKeys.all, "staff"] as const,
  roles: () => [...settingsKeys.all, "roles"] as const,
  hospitals: () => [...settingsKeys.all, "hospitals"] as const,
  sessions: () => [...settingsKeys.all, "sessions"] as const,
  audit: () => [...settingsKeys.all, "audit"] as const,
  auditPage: (page: number) => [...settingsKeys.audit(), "page", page] as const,
  auditVerify: () => [...settingsKeys.audit(), "verify"] as const,
  // Shared with the auth feature (the shell shows them too).
  me: sharedKeys.me,
  departments: sharedKeys.departments,
};
