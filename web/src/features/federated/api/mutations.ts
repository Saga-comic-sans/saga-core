import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { useT } from "@/i18n";
import { toastError } from "@/shared/lib/toast-error";
import { federatedKeys } from "./keys";
import { toSession } from "./mappers";
import { federatedService } from "./service";

// Invalidates federatedKeys.all: the session detail, the sessions list and the overview.
// The training run behind the session (workflows "requests") is updated by the node and arrives
// through the live "request" events.

export function useCancelFederatedSession() {
  const t = useT();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) => toSession(await federatedService.cancel(id)),
    onSuccess: () => toast.success(t("federated.cancel.done")),
    onSettled: () => qc.invalidateQueries({ queryKey: federatedKeys.all }),
    onError: toastError(t("federated.cancel.failed")),
  });
}
