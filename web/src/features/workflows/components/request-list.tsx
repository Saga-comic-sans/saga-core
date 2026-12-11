import { Link } from "@tanstack/react-router";
import { ArrowRightIcon, CheckIcon, ClockIcon, FlowArrowIcon, WarningOctagonIcon } from "@phosphor-icons/react";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Chip, StatusDot } from "@/components/ui/badges";
import { EmptyState, ErrorState, SkeletonLines } from "@/components/ui/feedback";
import { useNow } from "@/hooks/use-now";
import { ago, countdown } from "@/lib/format";
import { cx } from "@/lib/cx";
import { useT, type MessageKey } from "@/i18n";
import { useFulfilRequest } from "../api/mutations";
import { DANGER, REQUEST_STATUS, hospitalName } from "../lib/workflows";
import type { Hospital, NetworkRequest, WorkflowsTab } from "../types";

interface InboxProps {
  requests: NetworkRequest[];
  hospitals: Hospital[];
  onReview: (r: NetworkRequest) => void;
}

export function Inbox({ requests, hospitals, onReview }: InboxProps) {
  const t = useT();
  const now = useNow(1000);
  return (
    <Card className="overflow-hidden" aria-label={t("workflows.inbox.title")}>
      <div className="flex items-center justify-between px-5 pb-2 pt-4">
        <span className="flex items-center gap-2.5">
          <span className="relative flex size-2">
            <span className="absolute inset-0 animate-sync-pulse rounded-full bg-alert" />
            <span className="relative size-2 rounded-full bg-alert" />
          </span>
          <span className="text-section">{t("workflows.inbox.title")}</span>
          <span className="text-meta text-faint-foreground">{t("workflows.inbox.count", { n: requests.length })}</span>
        </span>
        <Link to="/workflows" search={{ tab: "incoming" }} className="flex items-center gap-1 text-body-strong hover:underline">
          {t("workflows.inbox.all")} <ArrowRightIcon size={14} className="rtl:rotate-180" />
        </Link>
      </div>
      {requests.map((r) => {
        const c = countdown(r.dueAt, now);
        const isCritical = r.danger === "critical";
        return (
          <div key={r.id} className="flex items-center gap-3.5 border-t border-separator px-5 py-3">
            <span className={cx("flex size-9 items-center justify-center rounded-control", isCritical ? "bg-alert-soft text-alert" : "bg-subtle")}>
              <WarningOctagonIcon size={18} />
            </span>
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="truncate text-body-strong">{r.title}</span>
              <span className="truncate text-meta text-faint-foreground">
                {t("workflows.request.from", { hospital: hospitalName(hospitals, r.fromHospitalId) })} · {ago(r.createdAt)}
              </span>
            </span>
            <Chip tone={isCritical || c.overdue ? "alert" : "neutral"} icon={<ClockIcon size={13} />}>
              <span className="tabular-nums">{t(c.overdue ? "workflows.request.overdue" : "workflows.request.answerWithin", { time: c.text })}</span>
            </Chip>
            <Button size="sm" variant="primary" onPress={() => onReview(r)}>{t("workflows.request.review")}</Button>
          </div>
        );
      })}
    </Card>
  );
}

const EMPTY: Record<Exclude<WorkflowsTab, "workflows">, { title: MessageKey; hint: MessageKey }> = {
  incoming: { title: "workflows.requests.emptyIncoming", hint: "workflows.requests.emptyIncomingHint" },
  outgoing: { title: "workflows.requests.emptyOutgoing", hint: "workflows.requests.emptyOutgoingHint" },
  history: { title: "workflows.requests.emptyHistory", hint: "workflows.requests.emptyHistoryHint" },
};

interface RequestListProps {
  tab: Exclude<WorkflowsTab, "workflows">;
  requests: NetworkRequest[];
  hospitals: Hospital[];
  isPending: boolean;
  isError: boolean;
  onRetry: () => void;
  onReview: (r: NetworkRequest) => void;
}

export function RequestList({ tab, requests, hospitals, isPending, isError, onRetry, onReview }: RequestListProps) {
  const t = useT();
  const fulfil = useFulfilRequest();
  if (isError) return <Card><ErrorState onRetry={onRetry} /></Card>;
  if (isPending) return <Card className="p-6"><SkeletonLines lines={6} /></Card>;
  if (requests.length === 0) {
    return (
      <Card>
        <EmptyState icon={FlowArrowIcon} title={t(EMPTY[tab].title)} description={t(EMPTY[tab].hint)} />
      </Card>
    );
  }
  const name = (id: string) => hospitalName(hospitals, id);
  return (
    <Card className="divide-y divide-separator overflow-hidden">
      {requests.map((r) => {
        const st = REQUEST_STATUS[r.status];
        const isIncoming = r.direction === "incoming";
        return (
          <div key={r.id} className="flex items-center gap-4 px-5 py-3.5">
            <StatusDot tone={DANGER[r.danger].tone} className="w-24">{t(DANGER[r.danger].label)}</StatusDot>
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="truncate text-body-strong">{r.title}</span>
              <span className="truncate text-meta text-faint-foreground">
                {isIncoming ? t("workflows.request.from", { hospital: name(r.fromHospitalId) }) : t("workflows.request.to", { hospitals: r.toHospitalIds.map(name).join(", ") })} ·{" "}
                {ago(r.createdAt)}
                {r.responder ? ` · ${t("workflows.request.answeredBy", { name: r.responder })}` : ""}
              </span>
              {r.note ? <span className="truncate text-meta text-muted-foreground">“{r.note}”</span> : null}
            </span>
            <StatusDot tone={st.tone} pulse={r.status === "pending"}>{t(st.label)}</StatusDot>
            {isIncoming && r.status === "pending" ? (
              <Button size="sm" variant="primary" onPress={() => onReview(r)}>{t("workflows.request.review")}</Button>
            ) : null}
            {!isIncoming && r.status === "accepted" ? (
              <Button size="sm" icon={CheckIcon} isDisabled={fulfil.isPending} onPress={() => fulfil.mutate(r.id)}>{t("workflows.request.fulfil")}</Button>
            ) : null}
          </div>
        );
      })}
    </Card>
  );
}
