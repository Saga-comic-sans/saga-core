import { CheckIcon, WarningIcon, XIcon } from "@phosphor-icons/react";
import { Button } from "@/components/ui/button";
import { Chip, StatusDot } from "@/components/ui/badges";
import { dayShort, time } from "@/lib/format";
import { useT } from "@/i18n";
import { DisabledReason } from "@/shared/components/common/disabled-reason";
import { useSetAlertStatus } from "../api/mutations";
import { oneDecimal, SEVERITY_LABEL, STATUS_LABEL, SYNDROME_LABEL } from "../lib/labels";
import type { OutbreakAlert } from "../types";

export interface AlertRowProps {
  alert: OutbreakAlert;
}

/** One alert: what rose, by how much, where, and what the member can do about it. */
export function AlertRow({ alert: a }: AlertRowProps) {
  const t = useT();
  const setStatus = useSetAlertStatus();
  const busy = setStatus.isPending;
  const readOnly = a.isLocal ? undefined : t("surveillance.alert.replicaReadOnly");
  const act = (status: "acknowledged" | "dismissed") => setStatus.mutate({ id: a.id, version: a.version, status });
  const when = `${dayShort(a.detectedAt)}, ${time(a.detectedAt)}`;

  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-4">
      <span className={a.isLive ? "flex size-9 shrink-0 items-center justify-center rounded-full bg-alert-soft text-alert" : "flex size-9 shrink-0 items-center justify-center rounded-full bg-subtle text-muted-foreground"}>
        <WarningIcon size={18} weight={a.isLive ? "fill" : "regular"} aria-hidden />
      </span>
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-body-strong">{t(SYNDROME_LABEL[a.syndrome])}</span>
          {a.isLive ? (
            <Chip tone={a.severity === "high" ? "alert" : "neutral"}>{t(SEVERITY_LABEL[a.severity])}</Chip>
          ) : null}
          <StatusDot tone={a.status === "open" ? "critical" : a.status === "acknowledged" ? "attention" : "neutral"} className="text-meta">
            {t(STATUS_LABEL[a.status])}
          </StatusDot>
        </div>
        <p className="text-meta text-muted-foreground">
          {t("surveillance.alert.summary", { observed: a.observed, expected: oneDecimal(a.expected) })}
          {" · "}
          {t("surveillance.alert.peak", { peak: a.peakObserved })}
          {" · "}
          {t("surveillance.alert.detected", { when })}
        </p>
        <p className="flex flex-wrap items-center gap-2 text-meta text-faint-foreground">
          <span>{a.isLocal ? t("surveillance.alert.thisHospital") : a.hospitalName}</span>
          <span className="text-mono">{a.hospitalNode}</span>
          <Chip tone="outline">{a.isShared ? t("surveillance.alert.shared") : t("surveillance.alert.notShared")}</Chip>
        </p>
      </div>
      {a.isLive ? (
        <div className="flex shrink-0 items-center gap-2">
          {a.status === "open" ? (
            <DisabledReason reason={readOnly}>
              <Button size="sm" icon={CheckIcon} isDisabled={busy || !a.isLocal} onPress={() => act("acknowledged")}>
                {t("surveillance.alert.acknowledge")}
              </Button>
            </DisabledReason>
          ) : null}
          <DisabledReason reason={readOnly}>
            <Button size="sm" variant="ghost" icon={XIcon} isDisabled={busy || !a.isLocal} onPress={() => act("dismissed")}>
              {t("surveillance.alert.dismiss")}
            </Button>
          </DisabledReason>
        </div>
      ) : null}
    </li>
  );
}
