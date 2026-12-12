import { useMutation, useQueryClient } from "@tanstack/react-query";
import { authKeys } from "./keys";
import { authService } from "./service";
import type { JoinInput } from "../types";
import type { DepartmentId } from "@/mocks/types";
import { useDepartment } from "@/stores/ui";

// A new session starts in the member's own department, not the one the previous member left selected.
const signedIn = (me: { departmentId?: string | null }) => {
  if (me.departmentId) useDepartment.getState().setDept(me.departmentId as DepartmentId);
};

export function useSignIn() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ email, password }: { email: string; password: string }) => authService.signIn(email, password),
    onSuccess: (me) => {
      signedIn(me);
      qc.setQueryData(authKeys.me, me);
    },
  });
}

export function useJoin() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: JoinInput) => authService.join(input),
    onSuccess: (me) => {
      signedIn(me);
      qc.setQueryData(authKeys.me, me);
    },
  });
}

export function useSignOut() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: authService.signOut,
    onSettled: () => qc.clear(),
  });
}

export function useVerifySecondFactor() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (code: string) => authService.verifySecondFactor(code),
    onSuccess: () => qc.invalidateQueries(),
  });
}
