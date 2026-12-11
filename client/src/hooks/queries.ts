import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import * as patients from "@/api/patients";
import * as resources from "@/api/resources";
import * as network from "@/api/network";
import * as workflows from "@/api/workflows";
import * as insights from "@/api/insights";
import * as settings from "@/api/settings";
import { search } from "@/api/search";
import * as assistant from "@/api/assistant";
import type { Column, DepartmentId, Workflow } from "@/mocks/types";

export const keys = {
  patients: (q: patients.PatientQuery) => ["patients", q] as const,
  patient: (id: string) => ["patient", id] as const,
  columns: (dept: DepartmentId) => ["columns", dept] as const,
  resources: (dept: DepartmentId) => ["resources", dept] as const,
  hospitals: ["hospitals"] as const,
  workflows: ["workflows"] as const,
  workflow: (id: string) => ["workflow", id] as const,
  requests: ["requests"] as const,
  analytics: (dept: DepartmentId) => ["analytics", dept] as const,
  notifications: ["notifications"] as const,
  audit: ["audit"] as const,
  settings: ["settings"] as const,
  me: ["me"] as const,
  staff: ["staff"] as const,
  search: (q: string, dept: DepartmentId) => ["search", q, dept] as const,
  threads: ["threads"] as const,
  thread: (id: string) => ["thread", id] as const,
};

const fail = (title: string) => (e: unknown) => toast.error(title, { description: e instanceof Error ? e.message : "Try again in a moment." });

/* ----- Patients ----- */
export const usePatients = (q: patients.PatientQuery) => useQuery({ queryKey: keys.patients(q), queryFn: () => patients.listPatients(q), placeholderData: keepPreviousData });
export const usePatient = (id: string) => useQuery({ queryKey: keys.patient(id), queryFn: () => patients.getPatient(id), enabled: !!id });
export const useColumns = (dept: DepartmentId) => useQuery({ queryKey: keys.columns(dept), queryFn: () => patients.getColumns(dept) });

export function useUpdatePatient() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, patch }: { id: string; patch: patients.PatientPatch }) => patients.updatePatient(id, patch),
    onSuccess: (p) => {
      qc.invalidateQueries({ queryKey: ["patients"] });
      qc.setQueryData(keys.patient(p.id), p);
    },
    onError: fail("Could not save the change"),
  });
}

export function useCreatePatient() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: patients.createPatient,
    onSuccess: (p) => {
      qc.invalidateQueries({ queryKey: ["patients"] });
      toast.success(`${p.firstName} ${p.lastName} admitted`, { description: `MRN ${p.mrn} · saved on node-03` });
    },
    onError: fail("Could not admit the patient"),
  });
}

export function useImportPatients() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: patients.importPatients,
    onSuccess: (ps) => {
      qc.invalidateQueries({ queryKey: ["patients"] });
      toast.success(`${ps.length} patients imported`, { description: "Saved on node-03 · they sync to the network on the next cycle" });
    },
    onError: fail("Import failed"),
  });
}

export function useAddColumn(dept: DepartmentId) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (c: Omit<Column, "id" | "builtIn" | "visible">) => patients.addColumn(dept, c),
    onSuccess: (c) => {
      qc.invalidateQueries({ queryKey: keys.columns(dept) });
      qc.invalidateQueries({ queryKey: ["patients"] });
      toast.success(`Column “${c.label}” added`, { description: c.shared ? "Shared with the network on the next sync." : "Kept on this hospital only." });
    },
    onError: fail("Could not add the column"),
  });
}

export function useUpdateColumn(dept: DepartmentId) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, patch }: { id: string; patch: Partial<Column> }) => patients.updateColumn(dept, id, patch),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.columns(dept) }),
  });
}

export function useRemoveColumn(dept: DepartmentId) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => patients.removeColumn(dept, id),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.columns(dept) }),
  });
}

export function useSaveRecord(id: string) {
  const qc = useQueryClient();
  return useMutation({ mutationFn: (html: string) => patients.saveRecord(id, html), onSuccess: () => qc.invalidateQueries({ queryKey: keys.patient(id) }), onError: fail("Could not save the record") });
}

export function useAddComment(id: string) {
  const qc = useQueryClient();
  return useMutation({ mutationFn: (body: string) => patients.addComment(id, body), onSuccess: () => qc.invalidateQueries({ queryKey: keys.patient(id) }) });
}

export function useShareRecord(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (hospitalId: string) => patients.shareRecord(id, hospitalId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: keys.patient(id) });
      toast.success("Record shared read-only", { description: "The hospital can open it until the link expires in 7 days." });
    },
  });
}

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
export const useAudit = () => useQuery({ queryKey: keys.audit, queryFn: insights.listAudit });

export function useMarkRead() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: insights.markNotificationsRead, onSuccess: () => qc.invalidateQueries({ queryKey: keys.notifications }) });
}

export const useSettings = () => useQuery({ queryKey: keys.settings, queryFn: settings.getSettings });
export const useMe = () => useQuery({ queryKey: keys.me, queryFn: settings.getMe, staleTime: Infinity });
export const useStaff = () => useQuery({ queryKey: keys.staff, queryFn: settings.listStaff });

export function useUpdateSettings() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: settings.updateSettings, onSuccess: (s) => { qc.setQueryData(keys.settings, s); qc.invalidateQueries({ queryKey: keys.hospitals }); toast.success("Settings saved on node-03"); } });
}

export function useUpdateMe() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: settings.updateMe, onSuccess: (u) => { qc.setQueryData(keys.me, u); toast.success("Profile updated"); } });
}

export function useInviteStaff() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: settings.inviteStaff, onSuccess: (s) => { qc.invalidateQueries({ queryKey: keys.staff }); toast.success(`Invitation sent to ${s.email}`); } });
}

export function useUpdateStaff() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: ({ id, patch }: { id: string; patch: Parameters<typeof settings.updateStaff>[1] }) => settings.updateStaff(id, patch), onSuccess: () => qc.invalidateQueries({ queryKey: keys.staff }) });
}

export function useRemoveStaff() {
  const qc = useQueryClient();
  return useMutation({ mutationFn: settings.removeStaff, onSuccess: () => { qc.invalidateQueries({ queryKey: keys.staff }); toast.success("Member removed"); } });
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
