// Invalidation map. Every write changes the record (events, versions) of one patient.
// | mutation            | keys                                                       |
// | useSaveRecord       | recordKeys.detail(id) (the editor keeps its text)          |
// | useSignRecord       | recordKeys.detail(id)                                      |
// | useRestoreVersion   | recordKeys.detail(id)                                      |
// | useAddComment       | recordKeys.detail(id)                                      |
// | useResolveComment   | recordKeys.detail(id)                                      |
// | useUploadFile       | recordKeys.files(id), recordKeys.detail(id) (activity)     |
// | useShareRecord      | sets recordKeys.detail(id); recordKeys.patientLists (sharedWith) |
// | useRevokeShare      | recordKeys.detail(id), recordKeys.patientLists (sharedWith) |
// | useAddVital         | recordKeys.detail(id)                                      |
// | useAddMedication    | recordKeys.detail(id) (list and activity)                  |
// A 409 from save, sign or restore is handled by the caller (reload action), not toasted here.
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { isApiError } from "@/shared/api/errors";
import { toastError } from "@/shared/lib/toast-error";
import { recordKeys } from "./keys";
import { recordService } from "./service";
import type { Medication, ShareRequest, Vital } from "../types";

const unlessConflict = (title: string) => (e: Error) => (isApiError(e, 409) ? undefined : toastError(title)(e));

export function useSaveRecord(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ html, baseVersion }: { html: string; baseVersion: number }) => recordService.save(id, html, baseVersion),
    // Not awaited: the editor moves its base version on success before the refetch lands.
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: recordKeys.detail(id), exact: true });
    },
    onError: unlessConflict("Could not save the record"),
  });
}

export function useSignRecord(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => recordService.sign(id),
    onSuccess: (v) => {
      qc.invalidateQueries({ queryKey: recordKeys.detail(id), exact: true });
      toast.success("Entry signed", { description: `${v.label.replace(" · live", "")} is now locked` });
    },
    onError: unlessConflict("Could not sign the entry"),
  });
}

export function useRestoreVersion(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (versionId: string) => recordService.restore(id, versionId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: recordKeys.detail(id), exact: true });
      toast.success("Restored as a new version", { description: "Nothing is overwritten: the previous text stays in the history." });
    },
    onError: unlessConflict("Could not restore the version"),
  });
}

/** A comment, or a reply when parentId is set. */
export function useAddComment(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ body, parentId }: { body: string; parentId?: string }) => recordService.addComment(id, { body, section: "Clinical notes", parentId }),
    onSuccess: () => qc.invalidateQueries({ queryKey: recordKeys.detail(id), exact: true }),
    onError: toastError("Could not post the comment"),
  });
}

export function useResolveComment(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ commentId, resolved }: { commentId: string; resolved: boolean }) => recordService.resolveComment(id, commentId, resolved),
    onSuccess: () => qc.invalidateQueries({ queryKey: recordKeys.detail(id), exact: true }),
    onError: toastError("Could not update the comment"),
  });
}

export function useUploadFile(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (file: File) => recordService.upload(id, file),
    onSuccess: (f) => {
      qc.invalidateQueries({ queryKey: recordKeys.detail(id) });
      toast.success(`${f.name} attached`, { description: "Stored on this node" });
    },
    onError: toastError("Could not attach the file"),
  });
}

export function useShareRecord(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: ShareRequest) => recordService.share(id, body),
    onSuccess: (p) => {
      qc.setQueryData(recordKeys.detail(id), p);
      qc.invalidateQueries({ queryKey: recordKeys.patientLists });
      toast.success("Record shared read-only", { description: "The hospital can open it until the share expires." });
    },
    // 422 (purpose, expiry) is shown in the dialog.
    onError: toastError("Could not share the record", true),
  });
}

export function useRevokeShare(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (shareId: string) => recordService.revokeShare(id, shareId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: recordKeys.detail(id), exact: true });
      qc.invalidateQueries({ queryKey: recordKeys.patientLists });
      toast.success("Share revoked", { description: "The hospital can no longer open this record." });
    },
    onError: toastError("Could not revoke the share"),
  });
}

export function useAddVital(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: Vital) => recordService.addVital(id, v),
    onSuccess: (v) => {
      qc.invalidateQueries({ queryKey: recordKeys.detail(id), exact: true });
      toast.success(`${v.label} recorded`, { description: v.state === "critical" ? "Critical: the care team was alerted." : undefined });
    },
    // 422 is shown in the form.
    onError: toastError("Could not record the vital", true),
  });
}

export function useAddMedication(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (m: Medication) => recordService.addMedication(id, m),
    onSuccess: (m) => {
      qc.invalidateQueries({ queryKey: recordKeys.detail(id), exact: true });
      toast.success(`${m.name} ${m.dose} prescribed`);
    },
    // 422 is shown in the form.
    onError: toastError("Could not prescribe", true),
  });
}
