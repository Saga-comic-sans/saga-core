import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { settingsKeys } from "./keys";
import { settingsService } from "./service";
import type { DepartmentPatch, InviteInput, StaffPatch } from "../types";

const fail = (title: string) => (e: Error) => toast.error(title, { description: e.message || "Try again in a moment." });

function useRefresh() {
  const qc = useQueryClient();
  return () => {
    qc.invalidateQueries({ queryKey: settingsKeys.all });
    qc.invalidateQueries({ queryKey: settingsKeys.staff() });
    qc.invalidateQueries({ queryKey: settingsKeys.hospitals() });
  };
}

export function useUpdateSettings() {
  const qc = useQueryClient();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: settingsService.update,
    onSuccess: (s) => {
      qc.setQueryData(settingsKeys.node(), s);
      refresh();
      toast.success(`Settings saved on ${s.node}`);
    },
    onError: fail("Could not save the settings"),
  });
}

export function useUpdateMe() {
  const qc = useQueryClient();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: settingsService.updateMe,
    onSuccess: (me) => {
      qc.setQueryData(settingsKeys.me, me);
      refresh();
      toast.success("Profile updated");
    },
    onError: fail("Could not update the profile"),
  });
}

export function useChangePassword() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: settingsService.changePassword,
    onSuccess: () => {
      refresh();
      toast.success("Password changed", { description: "Your other sessions were signed out." });
    },
  });
}

export function useRevokeSession() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: settingsService.revokeSession,
    onSuccess: () => {
      refresh();
      toast.success("Session signed out");
    },
    onError: fail("Could not sign the session out"),
  });
}

export function useInviteStaff() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (input: InviteInput) => settingsService.invite(input),
    onSuccess: (r) => {
      refresh();
      toast.success(`Invitation created for ${r.staff.email}`);
    },
  });
}

export function useUpdateStaff() {
  const qc = useQueryClient();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({ id, patch }: { id: string; patch: StaffPatch }) => settingsService.updateStaff(id, patch),
    onSuccess: () => {
      refresh();
      qc.invalidateQueries({ queryKey: settingsKeys.me });
    },
    onError: fail("Could not change the member"),
  });
}

export function useRemoveStaff() {
  const refresh = useRefresh();
  return useMutation({
    mutationFn: settingsService.removeStaff,
    onSuccess: () => {
      refresh();
      toast.success("Member removed");
    },
    onError: fail("Could not remove the member"),
  });
}

export function useResetDemoData() {
  return useMutation({
    mutationFn: settingsService.resetDemoData,
    onSuccess: () => window.location.reload(),
    onError: fail("Could not reset the demo data"),
  });
}

export function useUpdateDepartment() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, patch }: { id: string; patch: DepartmentPatch }) => settingsService.updateDepartment(id, patch),
    onSuccess: (d) => {
      qc.invalidateQueries({ queryKey: settingsKeys.departments });
      toast.success(d.closed ? `${d.name} is closed` : `${d.name} is open`, { description: d.closed ? "It takes no new patients. Everything else keeps working." : undefined });
    },
    onError: fail("Could not change the department"),
  });
}
