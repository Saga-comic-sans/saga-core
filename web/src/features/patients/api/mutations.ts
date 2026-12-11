// Invalidation map. Every write changes the list (rows, counts) and may change an open record.
// | mutation            | keys                                                         |
// | useCreatePatient    | patientsKeys.lists()                                         |
// | useImportPatients   | patientsKeys.lists()                                         |
// | useUpdatePatient    | patientsKeys.lists(), patientsKeys.records (record of that patient) |
// | useAddColumn        | patientsKeys.columns(dept), patientsKeys.lists() (new null values) |
// | useUpdateColumn     | patientsKeys.columns(dept)                                   |
// | useRemoveColumn     | patientsKeys.columns(dept), patientsKeys.lists()             |
// | useExportPatients   | none (read only)                                             |
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { isApiError } from "@/shared/api/errors";
import { downloadBlob } from "@/shared/lib/download";
import { fullName } from "@/shared/lib/patient";
import { toastError } from "@/shared/lib/toast-error";
import { patientsKeys } from "./keys";
import { patientsService } from "./service";
import type { ColumnPatch, NewColumn, NewPatient, PatientPatch, PatientQuery, PatientSummary } from "../types";

export function useCreatePatient() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: NewPatient) => patientsService.create(input),
    onSuccess: (p) => {
      qc.invalidateQueries({ queryKey: patientsKeys.lists() });
      toast.success(`${fullName(p)} admitted`, { description: `MRN ${p.mrn} · saved on this node` });
    },
    onError: toastError("Could not admit the patient", true),
  });
}

export function useImportPatients() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (rows: NewPatient[]) => patientsService.import(rows),
    onSuccess: (ps) => {
      qc.invalidateQueries({ queryKey: patientsKeys.lists() });
      toast.success(`${ps.length} patients imported`, { description: "Saved on this node · they sync to the network on the next cycle" });
    },
    // 422 names the bad rows; the dialog shows them.
    onError: toastError("Import failed", true),
  });
}

export function useUpdatePatient() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ patient, patch }: { patient: Pick<PatientSummary, "id" | "version">; patch: PatientPatch }) => patientsService.update(patient.id, patient.version, patch),
    onSuccess: (p) => {
      qc.invalidateQueries({ queryKey: patientsKeys.lists() });
      qc.invalidateQueries({ queryKey: [...patientsKeys.records, p.id] });
    },
    onError: (e, { patient }) => {
      if (isApiError(e, 409)) {
        qc.invalidateQueries({ queryKey: patientsKeys.lists() });
        qc.invalidateQueries({ queryKey: [...patientsKeys.records, patient.id] });
        toast.error("Someone changed this patient first", { description: "The list was reloaded with their change. Make yours again." });
      } else toastError("Could not save the change")(e);
    },
  });
}

export function useAddColumn(dept: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (c: NewColumn) => patientsService.addColumn(dept, c),
    onSuccess: (c) => {
      qc.invalidateQueries({ queryKey: patientsKeys.columns(dept) });
      qc.invalidateQueries({ queryKey: patientsKeys.lists() });
      toast.success(`Column “${c.label}” added`, { description: c.shared ? "Shared with the network on the next sync." : "Kept on this hospital only." });
    },
    onError: columnError("Could not add the column"),
  });
}

export function useUpdateColumn(dept: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ key, patch }: { key: string; patch: ColumnPatch }) => patientsService.updateColumn(dept, key, patch),
    onSuccess: () => qc.invalidateQueries({ queryKey: patientsKeys.columns(dept) }),
    onError: columnError("Could not change the column"),
  });
}

export function useRemoveColumn(dept: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (key: string) => patientsService.removeColumn(dept, key),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: patientsKeys.columns(dept) });
      qc.invalidateQueries({ queryKey: patientsKeys.lists() });
      toast.success("Column removed");
    },
    onError: columnError("Could not remove the column"),
  });
}

/** Columns are an admin or head-of-department change: say so on 403. */
const columnError = (title: string) => (e: Error) =>
  isApiError(e, 403) && e.code !== "second_factor_required"
    ? toast.error(title, { description: "Only an administrator or the head of this department can change the columns." })
    : toastError(title, true)(e);

/** Export button: the node renders the CSV of the current filters (all pages, custom columns included). */
export function useExportPatients() {
  return useMutation({
    mutationFn: (query: PatientQuery) => patientsService.exportCsv(query),
    onSuccess: (blob, query) => {
      const name = `saga-${query.dept}-patients.csv`;
      downloadBlob(name, blob);
      toast.success("Patients exported", { description: name });
    },
    onError: toastError("Could not export the patients"),
  });
}
