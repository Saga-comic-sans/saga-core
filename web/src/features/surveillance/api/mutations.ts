import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useT } from "@/i18n";
import { toastError } from "@/shared/lib/toast-error";
import { surveillanceKeys } from "./keys";
import { toScanResult } from "./mappers";
import { surveillanceService } from "./service";
import type { AlertAction } from "../types";

// Both mutations invalidate surveillanceKeys.all: the alert lists (also read by the nav badge and
// the network map) and the signals.

export function useScanSurveillance() {
  const t = useT();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async () => toScanResult(await surveillanceService.scan()),
    onSuccess: () => qc.invalidateQueries({ queryKey: surveillanceKeys.all }),
    onError: toastError(t("surveillance.scan.failed")),
  });
}

export function useSetAlertStatus() {
  const t = useT();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, version, status }: { id: string; version: number; status: AlertAction }) => surveillanceService.setStatus(id, version, status),
    onSettled: () => qc.invalidateQueries({ queryKey: surveillanceKeys.all }),
    onError: toastError(t("surveillance.alert.failed")),
  });
}
