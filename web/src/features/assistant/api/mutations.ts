// Invalidation map: threads are this member's own and only this feature shows them.
// | mutation                   | keys                                                 |
// | useAskAssistant            | assistantKeys.detail(thread) set, assistantKeys.lists |
// | useRenameAssistantThread   | assistantKeys.detail(thread) set, assistantKeys.lists |
// | useDeleteAssistantThread   | assistantKeys.all                                    |
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { useT } from "@/i18n";
import { assistantKeys } from "./keys";
import { assistantService } from "./service";
import type { AskInput } from "../types";

export function useAskAssistant() {
  const qc = useQueryClient();
  const t = useT();
  return useMutation({
    mutationFn: (body: AskInput) => assistantService.ask(body),
    onSuccess: (thread) => {
      qc.setQueryData(assistantKeys.detail(thread.id), thread);
      qc.invalidateQueries({ queryKey: assistantKeys.lists() });
    },
    onError: (e: Error) => toast.error(t("assistant.askFailed"), { description: e.message || t("assistant.tryAgain") }),
  });
}

export function useRenameAssistantThread() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, title }: { id: string; title: string }) => assistantService.rename(id, title),
    onSuccess: (thread) => {
      qc.setQueryData(assistantKeys.detail(thread.id), thread);
      qc.invalidateQueries({ queryKey: assistantKeys.lists() });
    },
  });
}

export function useDeleteAssistantThread() {
  const qc = useQueryClient();
  const t = useT();
  return useMutation({
    mutationFn: (id: string) => assistantService.remove(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: assistantKeys.all }),
    onError: (e: Error) => toast.error(t("assistant.deleteFailed"), { description: e.message || t("assistant.tryAgain") }),
  });
}
