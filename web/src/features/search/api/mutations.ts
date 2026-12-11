// | mutation          | keys                                                          |
// | useRequestAccess  | searchKeys.all (the hit stays "request access" until answered) |
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { toastError } from "@/shared/lib/toast-error";
import { searchKeys } from "./keys";
import { searchService } from "./service";
import type { RemoteRequest } from "./mappers";

/** ⌘K "Request access": queued when the hospital is offline, pending otherwise. Messages come from the catalogue. */
export function useRequestAccess(messages: { title: string; queued: (hospital: string) => string; pending: (hospital: string) => string; error: string }) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (r: RemoteRequest) => searchService.requestAccess({ hospitalId: r.hospitalId, patientRef: r.patientRef, reason: "Requested from the search palette" }),
    onSuccess: (res, r) => {
      qc.invalidateQueries({ queryKey: searchKeys.all });
      toast.success(messages.title, { description: res.status === "queued" ? messages.queued(r.hospitalName) : messages.pending(r.hospitalName) });
    },
    onError: toastError(messages.error),
  });
}
