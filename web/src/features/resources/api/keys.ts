import { sharedKeys } from "@/shared/api/keys";

export const resourcesKeys = {
  all: ["resources"] as const,
  hospitals: sharedKeys.hospitals,
  lists: () => [...resourcesKeys.all, "list"] as const,
  list: (dept: string) => [...resourcesKeys.lists(), dept] as const,
};
