import { useMutation, useQueryClient } from "@tanstack/react-query";
import { authKeys } from "./keys";
import { authService } from "./service";
import type { JoinInput } from "../types";

export function useSignIn() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ email, password }: { email: string; password: string }) => authService.signIn(email, password),
    onSuccess: (me) => qc.setQueryData(authKeys.me, me),
  });
}

export function useJoin() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: JoinInput) => authService.join(input),
    onSuccess: (me) => qc.setQueryData(authKeys.me, me),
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
