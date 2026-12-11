import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import * as assistant from "@/api/assistant";
import type { DepartmentId } from "@/mocks/types";

export const keys = {
  hospitals: ["hospitals"] as const,
  threads: ["threads"] as const,
  thread: (id: string) => ["thread", id] as const,
};

const fail = (title: string) => (e: unknown) => toast.error(title, { description: e instanceof Error ? e.message : "Try again in a moment." });

// Hospitals come from the node API (membership from PD, live capacity from each node).
export { useNetworkHospitals as useHospitals } from "@/features/workflows";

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
