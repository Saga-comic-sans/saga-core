// | mutation            | keys                |
// | useExportAnalytics  | none (read only)    |
import { useMutation } from "@tanstack/react-query";
import { toast } from "sonner";
import { downloadBlob } from "@/shared/lib/download";
import { toastError } from "@/shared/lib/toast-error";
import { analyticsService } from "./service";
import type { AnalyticsPeriod } from "../types";

/** Export report: the node renders the CSV (every widget, one section each) and the browser saves it. */
export function useExportAnalytics(successTitle: string, errorTitle: string) {
  return useMutation({
    mutationFn: ({ dept, period }: { dept: string; period: AnalyticsPeriod }) => analyticsService.exportCsv(dept, period),
    onSuccess: (blob, { dept, period }) => {
      const name = `saga-${dept}-analytics-${period}.csv`;
      downloadBlob(name, blob);
      toast.success(successTitle, { description: name });
    },
    onError: toastError(errorTitle),
  });
}
