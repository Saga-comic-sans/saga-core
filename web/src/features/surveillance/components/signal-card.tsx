import { Card } from "@/components/ui/card";
import { StatusDot, type StatusTone } from "@/components/ui/badges";
import { useT } from "@/i18n";
import { LEVEL_LABEL, oneDecimal, SYNDROME_LABEL } from "../lib/labels";
import type { Signal, SignalLevel } from "../types";
import { TrendChart } from "./trend-chart";

const TONE: Record<SignalLevel, StatusTone> = { normal: "good", watch: "attention", alert: "critical" };

export interface SignalCardProps {
  signal: Signal;
}

/** One syndrome: its level, the last 24 h against the baseline, and the trend. */
export function SignalCard({ signal }: SignalCardProps) {
  const t = useT();
  const name = t(SYNDROME_LABEL[signal.syndrome]);
  return (
    <Card className="flex flex-col gap-3 p-5">
      <div className="flex items-start justify-between gap-2">
        <h3 className="text-body-strong">{name}</h3>
        <StatusDot tone={TONE[signal.level]} pulse={signal.level === "alert"}>
          {t(LEVEL_LABEL[signal.level])}
        </StatusDot>
      </div>
      <p className="text-meta text-faint-foreground">
        {signal.hasBaseline
          ? t("surveillance.signal.now", { observed: signal.observed, expected: oneDecimal(signal.expected) })
          : t("surveillance.signal.noBaseline")}
      </p>
      <TrendChart points={signal.points} level={signal.level} label={t("surveillance.chart.label", { syndrome: name, days: signal.points.length })} />
    </Card>
  );
}
