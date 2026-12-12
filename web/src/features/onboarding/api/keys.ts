import { sharedKeys } from "@/shared/api/keys";

export const onboardingKeys = {
  all: ["onboarding"] as const,
  setup: () => [...onboardingKeys.all, "setup"] as const,
  roles: () => [...onboardingKeys.all, "roles"] as const,
  me: sharedKeys.me,
  departments: () => sharedKeys.departments,
  staff: () => sharedKeys.staff,
};
