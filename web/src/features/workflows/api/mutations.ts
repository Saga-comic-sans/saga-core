import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { workflowsKeys } from "./keys";
import { fromWorkflow, toWorkflow } from "./mappers";
import { workflowsService } from "./service";
import type { Workflow } from "../types";

const fail = (title: string) => (e: Error) => toast.error(title, { description: e.message });

export function useSaveWorkflow() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ wf, publish }: { wf: Workflow; publish?: boolean }) => {
      const saved = await workflowsService.save(fromWorkflow(wf));
      return toWorkflow(publish ? await workflowsService.publish(saved.id) : saved);
    },
    onSuccess: (w) => {
      qc.invalidateQueries({ queryKey: workflowsKeys.lists() });
      qc.invalidateQueries({ queryKey: workflowsKeys.detail(w.id) });
    },
    onError: fail("Could not save the workflow"),
  });
}

export function useCreateWorkflow() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async () => toWorkflow(await workflowsService.create()),
    onSuccess: () => qc.invalidateQueries({ queryKey: workflowsKeys.lists() }),
    onError: fail("Could not create the workflow"),
  });
}

export function useSetWorkflowStatus() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, status }: { id: string; status: "active" | "archived" }) => toWorkflow(await workflowsService.setStatus(id, status)),
    onSuccess: () => qc.invalidateQueries({ queryKey: workflowsKeys.all }),
    onError: fail("Could not change the workflow"),
  });
}

export function useExecuteWorkflow() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, values, targets }: { id: string; values: Record<string, string>; targets?: string[] }) =>
      workflowsService.execute(id, values, targets),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: workflowsKeys.requests });
      qc.invalidateQueries({ queryKey: workflowsKeys.lists() });
      toast.success("Request sent to the network", {
        description: `${r.toHospitalIds.length} hospitals notified · answer due ${new Date(r.dueAt).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}`,
      });
    },
    onError: fail("Could not launch the workflow"),
  });
}

export function useRespondRequest() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, status, note }: { id: string; status: "accepted" | "declined"; note?: string }) => workflowsService.respond(id, status, note || undefined),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: workflowsKeys.requests });
      toast.success(r.status === "accepted" ? "Request accepted" : "Request declined", {
        description: "The requesting hospital receives your answer as soon as it is reachable.",
      });
    },
    onError: fail("Could not answer the request"),
  });
}

export function useFulfilRequest() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => workflowsService.fulfil(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: workflowsKeys.requests });
      toast.success("Request fulfilled", { description: "The hospitals that accepted are told." });
    },
    onError: fail("Could not mark the request fulfilled"),
  });
}
