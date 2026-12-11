import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import * as resources from "@/api/resources";
import * as network from "@/api/network";
import * as workflows from "@/api/workflows";
import * as insights from "@/api/insights";
import { search } from "@/api/search";
import * as assistant from "@/api/assistant";
import type { DepartmentId, Workflow } from "@/mocks/types";

export const keys = {
  resources: (dept: DepartmentId) => ["resources", dept] as const,
  hospitals: ["hospitals"] as const,
  workflows: ["workflows"] as const,
  workflow: (id: string) => ["workflow", id] as const,
  requests: ["requests"] as const,
  analytics: (dept: DepartmentId) => ["analytics", dept] as const,
  notifications: ["notifications"] as const,
  search: (q: string, dept: DepartmentId) => ["search", q, dept] as const,
  threads: ["threads"] as const,
  thread: (id: string) => ["thread", id] as const,
};

const fail = (title: string) => (e: unknown) => toast.error(title, { description: e instanceof Error ? e.message : "Try again in a moment." });

/* ----- Resources & network ----- */
export const useResources = (dept: DepartmentId) => useQuery({ queryKey: keys.resources(dept), queryFn: () => resources.listResources(dept) });

export function useSetShared(dept: DepartmentId) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, shared }: { id: string; shared: boolean }) => resources.setShared(id, shared),
    onMutate: async ({ id, shared }) => {
      await qc.cancelQueries({ queryKey: keys.resources(dept) });
      const prev = qc.getQueryData<resources.ResourceSummary>(keys.resources(dept));
      if (prev) qc.setQueryData(keys.resources(dept), { ...prev, items: prev.items.map((r) => (r.id === id ? { ...r, shared } : r)) });
      return { prev };
    },
    onError: (e, _v, ctx) => {
      if (ctx?.prev) qc.setQueryData(keys.resources(dept), ctx.prev);
      fail("Could not update sharing")(e);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: keys.resources(dept) }),
  });
}

export function useUpdateResource(dept: DepartmentId) {
  const qc = useQueryClient();
  return useMutation({ mutationFn: ({ id, patch }: { id: string; patch: Parameters<typeof resources.updateResource>[1] }) => resources.updateResource(id, patch), onSuccess: () => qc.invalidateQueries({ queryKey: keys.resources(dept) }) });
}

export function useCreateResource(dept: DepartmentId) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: resources.createResource,
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: keys.resources(dept) });
      toast.success(`${r.name} added`, { description: `${r.code} · ${r.location}` });
    },
  });
}

export const useHospitals = () => useQuery({ queryKey: keys.hospitals, queryFn: network.listHospitals, refetchInterval: 30_000 });

/* ----- Workflows ----- */
export const useWorkflows = () => useQuery({ queryKey: keys.workflows, queryFn: workflows.listWorkflows });
export const useWorkflow = (id: string) => useQuery({ queryKey: keys.workflow(id), queryFn: () => workflows.getWorkflow(id) });
export const useRequests = () => useQuery({ queryKey: keys.requests, queryFn: workflows.listRequests, refetchInterval: 15_000 });

export function useSaveWorkflow() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ wf, publish }: { wf: Workflow; publish?: boolean }) => workflows.saveWorkflow(wf, publish),
    onSuccess: (w, { publish }) => {
      qc.invalidateQueries({ queryKey: keys.workflows });
      qc.setQueryData(keys.workflow(w.id), w);
      toast.success(publish ? `Published to the network · v${w.version}` : "Draft saved on node-03");
    },
    onError: fail("Could not save the workflow"),
  });
}

export function useCreateWorkflow() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: workflows.createWorkflowDraft, onSuccess: () => qc.invalidateQueries({ queryKey: keys.workflows }) });
}

export function useSetWorkflowStatus() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: ({ id, status }: { id: string; status: Workflow["status"] }) => workflows.setWorkflowStatus(id, status), onSuccess: () => qc.invalidateQueries({ queryKey: keys.workflows }) });
}

export function useExecuteWorkflow() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, values, targets }: { id: string; values: Record<string, string>; targets?: string[] }) => workflows.executeWorkflow(id, values, targets),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: keys.requests });
      qc.invalidateQueries({ queryKey: keys.workflows });
      toast.success("Request sent to the network", { description: `${r.toHospitalIds.length} hospitals notified · answer due ${new Date(r.dueAt).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}` });
    },
    onError: fail("Could not launch the workflow"),
  });
}

export function useRespondRequest() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, status, note }: { id: string; status: "accepted" | "declined"; note?: string }) => workflows.respondToRequest(id, status, note),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: keys.requests });
      toast.success(r.status === "accepted" ? "Request accepted" : "Request declined", { description: r.status === "accepted" ? "The requesting hospital has been told. Resources are reserved." : "The request moves to the next hospital." });
    },
  });
}

/* ----- Insights, settings ----- */
export const useAnalytics = (dept: DepartmentId) => useQuery({ queryKey: keys.analytics(dept), queryFn: () => insights.getAnalytics(dept) });
export const useNotifications = () => useQuery({ queryKey: keys.notifications, queryFn: insights.listNotifications, refetchInterval: 20_000 });

export function useMarkRead() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: insights.markNotificationsRead, onSuccess: () => qc.invalidateQueries({ queryKey: keys.notifications }) });
}

export const useSearch = (q: string, dept: DepartmentId) => useQuery({ queryKey: keys.search(q, dept), queryFn: () => search(q, dept), enabled: q.trim().length > 0, placeholderData: keepPreviousData });

/* ----- Assistant ----- */
export const useThreads = () => useQuery({ queryKey: keys.threads, queryFn: assistant.listThreads });
export const useThread = (id?: string) => useQuery({ queryKey: keys.thread(id ?? ""), queryFn: () => assistant.getThread(id!), enabled: !!id });

export function useAsk() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { question: string; threadId?: string; patientId?: string; dept: DepartmentId }) => assistant.ask(v.question, v),
    onSuccess: (t) => {
      qc.setQueryData(keys.thread(t.id), t);
      qc.invalidateQueries({ queryKey: keys.threads });
    },
    onError: fail("The assistant could not answer"),
  });
}

export function useDeleteThread() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: assistant.deleteThread, onSuccess: () => qc.invalidateQueries({ queryKey: keys.threads }), onError: fail("Could not delete the conversation") });
}

export function useRenameThread() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: ({ id, title }: { id: string; title: string }) => assistant.renameThread(id, title), onSuccess: () => qc.invalidateQueries({ queryKey: keys.threads }) });
}
