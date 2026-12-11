import { sharedKeys } from "@/shared/api/keys";

export const authKeys = {
  me: sharedKeys.me,
  departments: sharedKeys.departments,
  demoSecondFactor: ["auth", "demo-second-factor"] as const,
};
