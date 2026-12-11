import { sharedKeys } from "@/shared/api/keys";

export const workflowsKeys = {
  all: ["workflows"] as const,
  lists: () => [...workflowsKeys.all, "list"] as const,
  detail: (id: string) => [...workflowsKeys.all, "detail", id] as const,
  requests: () => [...workflowsKeys.all, "requests"] as const,
  hospitals: () => sharedKeys.hospitals,
};
