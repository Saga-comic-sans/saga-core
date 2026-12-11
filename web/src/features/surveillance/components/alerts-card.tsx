import { ShieldCheckIcon } from "@phosphor-icons/react";
import { Card, CardHeader } from "@/components/ui/card";
import { ErrorState, SkeletonLines } from "@/components/ui/feedback";
import { SegmentedControl } from "@/components/ui/tabs";
import { useT } from "@/i18n";
import { useAlerts } from "../api/queries";
import type { AlertState } from "../types";
import { AlertRow } from "./alert-row";

export interface AlertsCardProps {
  state: AlertState;
  onStateChange: (state: AlertState) => void;
}

/** Live alerts by default; "All" adds the resolved and dismissed ones. */
export function AlertsCard({ state, onStateChange }: AlertsCardProps) {
  const t = useT();
  const alerts = useAlerts(state);

  return (
    <Card className="flex flex-col">
      <CardHeader
        className="p-5 pb-3"
        title={t("surveillance.alerts.title")}
        action={
          <SegmentedControl
            size="sm"
            aria-label={t("surveillance.alerts.title")}
            value={state}
            onChange={(v) => onStateChange(v === "all" ? "all" : "live")}
            items={[
              { id: "live", label: t("surveillance.alerts.live") },
              { id: "all", label: t("surveillance.alerts.all") },
            ]}
          />
        }
      />
      {alerts.isPending ? (
        <SkeletonLines lines={3} className="px-5 pb-5" />
      ) : alerts.isError ? (
        <ErrorState description={alerts.error.message} onRetry={() => alerts.refetch()} />
      ) : alerts.data.length === 0 ? (
        <EmptyAlerts state={state} />
      ) : (
        <ul className="divide-y divide-separator border-t border-separator">
          {alerts.data.map((a) => (
            <AlertRow key={a.id} alert={a} />
          ))}
        </ul>
      )}
    </Card>
  );
}

function EmptyAlerts({ state }: { state: AlertState }) {
  const t = useT();
  return (
    <div className="flex flex-col items-center gap-2 px-6 py-10 text-center">
      <span className="flex size-11 items-center justify-center rounded-full bg-subtle">
        <ShieldCheckIcon size={20} className="text-muted-foreground" aria-hidden />
      </span>
      <p className="text-body-strong">{state === "live" ? t("surveillance.alerts.empty") : t("surveillance.alerts.emptyAll")}</p>
      <p className="max-w-sm text-meta text-faint-foreground">{t("surveillance.alerts.emptyHint")}</p>
    </div>
  );
}
