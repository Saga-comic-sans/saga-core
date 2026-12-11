// Invalidation map. Live updates (GET /events "resource") also invalidate resourcesKeys.all.
// | mutation            | keys                                                            |
// | useSetShared        | resourcesKeys.list(dept): optimistic, rolled back on error      |
// | useUpdateResource   | resourcesKeys.all                                               |
// | useCreateResource   | resourcesKeys.all                                               |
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
    // 422 is shown in the dialog.
  });
}
