// Invalidation: every workflow mutation invalidates workflowsKeys.all (definitions,
// details and requests); launching and answering also change the notifications,
// which the node pushes over SSE.
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { translate, useLocale } from "@/i18n";
import { time } from "@/lib/format";
import { toastError } from "@/shared/lib/toast-error";
import { workflowsKeys } from "./keys";
import { toRequest, toWorkflow, toWorkflowWire } from "./mappers";
import { workflowsService } from "./service";
import type { Workflow } from "../types";

export function useCreateWorkflow() {
  const qc = useQueryClient();
  const locale = useLocale((s) => s.locale);
  return useMutation({
    mutationFn: async () => toWorkflow(await workflowsService.create()),
    onSuccess: () => qc.invalidateQueries({ queryKey: workflowsKeys.all }),
    onError: toastError(translate(locale, "workflows.toast.createFailed")),
  });
}

/** Saves the builder's definition, then publishes it when asked. */
export function useSaveWorkflow() {
  const qc = useQueryClient();
  const locale = useLocale((s) => s.locale);
  return useMutation({
    mutationFn: async ({ wf, publish }: { wf: Workflow; publish: boolean }) => {
      const saved = await workflowsService.save(toWorkflowWire(wf));
      return toWorkflow(publish ? await workflowsService.publish(saved.id) : saved);
    },
    onSuccess: (w, { publish }) => {
      qc.setQueryData(workflowsKeys.detail(w.id), toWorkflowWire(w));
      qc.invalidateQueries({ queryKey: workflowsKeys.all });
      if (publish) toast.success(translate(locale, "workflows.toast.published", { code: w.code }));
    },
    onError: toastError(translate(locale, "workflows.toast.saveFailed"), true),
  });
}

export function useSetWorkflowStatus() {
  const qc = useQueryClient();
  const locale = useLocale((s) => s.locale);
  return useMutation({
    mutationFn: async ({ id, status }: { id: string; status: "active" | "archived" }) => toWorkflow(await workflowsService.setStatus(id, status)),
    onSuccess: () => qc.invalidateQueries({ queryKey: workflowsKeys.all }),
    onError: toastError(translate(locale, "workflows.toast.statusFailed")),
  });
}

export function useRunWorkflow() {
  const qc = useQueryClient();
  const locale = useLocale((s) => s.locale);
  return useMutation({
    mutationFn: async ({ id, values, targets }: { id: string; values: Record<string, string>; targets?: string[] }) =>
      toRequest(await workflowsService.run(id, values, targets)),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: workflowsKeys.all });
      toast.success(translate(locale, "workflows.toast.sent"), {
        description: translate(locale, "workflows.toast.sentDetail", { n: r.toHospitalIds.length, due: time(r.dueAt) }),
      });
    },
    onError: toastError(translate(locale, "workflows.toast.runFailed"), true),
  });
}

export function useRespondRequest() {
  const qc = useQueryClient();
  const locale = useLocale((s) => s.locale);
  return useMutation({
    mutationFn: async ({ id, status, note }: { id: string; status: "accepted" | "declined"; note?: string }) =>
      toRequest(await workflowsService.respond(id, status, note)),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: workflowsKeys.all });
      const accepted = r.status === "accepted";
      toast.success(translate(locale, accepted ? "workflows.toast.accepted" : "workflows.toast.declined"), {
        description: translate(locale, accepted ? "workflows.toast.acceptedDetail" : "workflows.toast.declinedDetail"),
      });
    },
    onError: toastError(translate(locale, "workflows.toast.respondFailed"), true),
  });
}

export function useFulfilRequest() {
  const qc = useQueryClient();
  const locale = useLocale((s) => s.locale);
  return useMutation({
    mutationFn: async (id: string) => toRequest(await workflowsService.fulfil(id)),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: workflowsKeys.all });
      toast.success(translate(locale, "workflows.toast.fulfilled"), { description: r.title });
    },
    onError: toastError(translate(locale, "workflows.toast.fulfilFailed")),
  });
}
