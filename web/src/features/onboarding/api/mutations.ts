import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { onboardingKeys } from "./keys";
import { onboardingService } from "./service";
import type { RoleInput } from "../types";

const fail = (title: string) => (e: Error) => toast.error(title, { description: e.message || "Try again in a moment." });

export function useSetup() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: onboardingService.setup,
    onSuccess: (me) => {
      qc.setQueryData(onboardingKeys.setup(), { needed: false });
      qc.setQueryData(onboardingKeys.me, me);
      qc.invalidateQueries();
    },
  });
}

export function useSaveRole() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id?: string; body: RoleInput }) => (id ? onboardingService.updateRole(id, body) : onboardingService.createRole(body)),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: onboardingKeys.roles() });
      toast.success(`Role ${r.name} saved`);
    },
  });
}

export function useDeleteRole() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: onboardingService.deleteRole,
    onSuccess: () => qc.invalidateQueries({ queryKey: onboardingKeys.roles() }),
    onError: fail("Could not delete the role"),
  });
}

export function useInvite() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: onboardingService.invite,
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: onboardingKeys.staff() });
      toast.success(`Invitation created for ${r.staff.email}`);
    },
  });
}

export function useProvision() {
  return useMutation({ mutationFn: ({ hospital, city }: { hospital: string; city: string }) => onboardingService.provision(hospital, city) });
}

export function useRemoveNode() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => onboardingService.removeNode(id),
    onSettled: () => qc.invalidateQueries({ queryKey: [...onboardingKeys.all, "provisioned"] }),
  });
}
