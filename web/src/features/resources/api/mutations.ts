import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { translate, useLocale } from "@/i18n";
import { resourcesKeys } from "./keys";
import { resourcesService } from "./service";
import type { NewResource, ResourcePatch, ResourceSummary } from "../types";

const fail = (title: string) => (e: Error) => toast.error(title, { description: e.message });

export function useSetShared(dept: string) {
  const qc = useQueryClient();
  const locale = useLocale((s) => s.locale);
  const key = resourcesKeys.list(dept);
  return useMutation({
    mutationFn: ({ id, shared }: { id: string; shared: boolean }) => resourcesService.setShared(id, shared),
    onMutate: async ({ id, shared }) => {
      await qc.cancelQueries({ queryKey: key });
      const prev = qc.getQueryData<ResourceSummary>(key);
      if (prev) qc.setQueryData<ResourceSummary>(key, { ...prev, items: prev.items.map((r) => (r.id === id ? { ...r, shared } : r)) });
      return { prev };
    },
    onError: (e, _v, ctx) => {
      if (ctx?.prev) qc.setQueryData(key, ctx.prev);
      fail(translate(locale, "resources.toast.shareFailed"))(e);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: resourcesKeys.all }),
  });
}

export function useUpdateResource() {
  const qc = useQueryClient();
  const locale = useLocale((s) => s.locale);
  return useMutation({
    mutationFn: ({ id, patch, version }: { id: string; patch: ResourcePatch; version?: number }) => resourcesService.update(id, patch, version),
    onSuccess: () => qc.invalidateQueries({ queryKey: resourcesKeys.all }),
    onError: fail(translate(locale, "resources.toast.updateFailed")),
  });
}

export function useCreateResource() {
  const qc = useQueryClient();
  const locale = useLocale((s) => s.locale);
  return useMutation({
    mutationFn: (input: NewResource) => resourcesService.create(input),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: resourcesKeys.all });
      toast.success(translate(locale, "resources.toast.added", { name: r.name }), { description: `${r.code} · ${r.location}` });
    },
  });
}

export function useLendResource() {
  const qc = useQueryClient();
  const locale = useLocale((s) => s.locale);
  return useMutation({
    mutationFn: ({ id, ...body }: { id: string; hospitalId: string; quantity: number; dueAt: string }) => resourcesService.lend(id, body),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: resourcesKeys.all });
      toast.success(translate(locale, "resources.toast.lent"));
    },
    onError: fail(translate(locale, "resources.toast.updateFailed")),
  });
}

export function useReturnLoan() {
  const qc = useQueryClient();
  const locale = useLocale((s) => s.locale);
  return useMutation({
    mutationFn: (loanId: string) => resourcesService.returnLoan(loanId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: resourcesKeys.all });
      toast.success(translate(locale, "resources.toast.returned"));
    },
    onError: fail(translate(locale, "resources.toast.updateFailed")),
  });
}
