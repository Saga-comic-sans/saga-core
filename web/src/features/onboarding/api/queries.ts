import { queryOptions, useQuery } from "@tanstack/react-query";
import { onboardingKeys } from "./keys";
import { onboardingService } from "./service";

export const setupStatusOptions = () =>
  queryOptions({ queryKey: onboardingKeys.setup(), queryFn: onboardingService.status, staleTime: 0 });

export const useDepartments = () => useQuery({ queryKey: onboardingKeys.departments(), queryFn: onboardingService.departments });
export const useRoles = () => useQuery({ queryKey: onboardingKeys.roles(), queryFn: onboardingService.roles });
export const useStaff = () => useQuery({ queryKey: onboardingKeys.staff(), queryFn: onboardingService.staff });

export const useProvisionStatus = (id: string | null) =>
  useQuery({
    queryKey: [...onboardingKeys.all, "provision", id],
    queryFn: () => onboardingService.provisionStatus(id!),
    enabled: !!id,
    refetchInterval: (q) => (q.state.data?.status === "provisioning" || !q.state.data ? 1500 : false),
  });

export const useProvisionedNodes = (enabled: boolean) =>
  useQuery({ queryKey: [...onboardingKeys.all, "provisioned"], queryFn: onboardingService.provisionedNodes, enabled, retry: false });
