import { sharedKeys } from "@/shared/api/keys";

export const workflowsKeys = {
  all: ["workflows"] as const,
  lists: () => [...workflowsKeys.all, "list"] as const,
  detail: (id: string) => [...workflowsKeys.all, "detail", id] as const,
  requests: ["requests"] as const,
  log: (id: string) => ["requests", id, "log"] as const,
  hospitals: sharedKeys.hospitals,
};
