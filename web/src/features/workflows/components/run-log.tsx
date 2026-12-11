import {
  ArrowBendDownRightIcon,
  BellIcon,
  CheckCircleIcon,
  ClockCountdownIcon,
  GearSixIcon,
  PaperPlaneTiltIcon,
  ProhibitIcon,
  RocketLaunchIcon,
  SealCheckIcon,
  TrayArrowDownIcon,
  WarningIcon,
  XCircleIcon,
  type Icon,
} from "@phosphor-icons/react";
import { Drawer } from "@/components/ui/overlays";
import { Chip } from "@/components/ui/badges";
import { EmptyState, ErrorState, SkeletonLines } from "@/components/ui/feedback";
import { cx } from "@/lib/cx";
import { useRequestLog } from "../api/queries";
import type { NetworkRequest, RunLogEntry } from "../types";

const KIND: Record<string, { icon: Icon; label: string; tone?: "good" | "alert" | "muted" }> = {
  launched: { icon: RocketLaunchIcon, label: "Launched" },
  sent: { icon: PaperPlaneTiltIcon, label: "Sent" },
  waiting: { icon: ClockCountdownIcon, label: "Waiting list", tone: "muted" },
  delivered: { icon: TrayArrowDownIcon, label: "Delivered", tone: "good" },
  received: { icon: TrayArrowDownIcon, label: "Received" },
  accepted: { icon: CheckCircleIcon, label: "Accepted", tone: "good" },
  declined: { icon: XCircleIcon, label: "Declined" },
  asked_next: { icon: ArrowBendDownRightIcon, label: "Asked next" },
  cancelled: { icon: ProhibitIcon, label: "Not needed", tone: "muted" },
  escalated: { icon: WarningIcon, label: "Escalated", tone: "alert" },
  expired: { icon: ClockCountdownIcon, label: "Expired", tone: "muted" },
  fulfilled: { icon: SealCheckIcon, label: "Fulfilled", tone: "good" },
  action: { icon: GearSixIcon, label: "Step done", tone: "good" },
  action_skipped: { icon: GearSixIcon, label: "Step skipped", tone: "muted" },
  notified: { icon: BellIcon, label: "Notified" },
};

const time = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
const day = (iso: string) => new Date(iso).toLocaleDateString([], { day: "numeric", month: "short" });

/** Everything a run did on this hospital's node, oldest first, refreshed live. */
export function RunLogDrawer({ request, onClose }: { request: NetworkRequest; onClose: () => void }) {
  const log = useRequestLog(request.id);
  const scope = request.internal ? (request.toHospitalIds.length ? "This hospital and the network" : "Inside this hospital") : request.direction === "incoming" ? "From another hospital" : "To the network";
  return (
    <Drawer isOpen onOpenChange={(o) => !o && onClose()} title="Run log" width={480}>
      <div className="flex flex-col gap-5">
        <div className="flex flex-col gap-1.5">
          <span className="text-section">{request.title}</span>
          <span className="text-meta text-faint-foreground">{scope} · started {day(request.createdAt)} {time(request.createdAt)} · due {time(request.dueAt)}</span>
          {request.detail && <span className="text-body text-muted-foreground">{request.detail}</span>}
          <div className="flex gap-1.5 pt-1"><Chip tone="neutral">{request.status}</Chip><Chip tone="neutral">{request.id.slice(0, 8)}</Chip></div>
        </div>
        {log.isError && <ErrorState onRetry={() => log.refetch()} />}
        {log.isLoading && <SkeletonLines lines={6} />}
        {log.data && log.data.length === 0 && <EmptyState icon={ClockCountdownIcon} title="Nothing logged yet" description="Runs launched before logs existed have no history." />}
        {log.data && log.data.length > 0 && (
          <ol className="relative flex flex-col gap-4 border-l border-separator pl-5" aria-label="Run events">
            {log.data.map((e) => <LogLine key={e.id} e={e} />)}
          </ol>
        )}
      </div>
    </Drawer>
  );
}

function LogLine({ e }: { e: RunLogEntry }) {
  const k = KIND[e.kind] ?? { icon: GearSixIcon, label: e.kind };
  const I = k.icon;
  return (
    <li className="relative flex flex-col gap-0.5">
      <span className={cx("absolute -left-[31px] top-0 flex size-5 items-center justify-center rounded-full border bg-card", k.tone === "alert" ? "border-alert text-alert" : k.tone === "good" ? "border-primary text-foreground" : "border-border text-muted-foreground")}>
        <I size={12} weight={k.tone === "good" ? "bold" : "regular"} />
      </span>
      <span className="flex items-center gap-2">
        <span className="text-body-strong">{k.label}</span>
        {e.hospital && <span className="text-meta text-muted-foreground">· {e.hospital}</span>}
        <span className="ml-auto font-mono text-meta tabular-nums text-faint-foreground">{time(e.at)}</span>
      </span>
      <span className={cx("text-body", k.tone === "muted" ? "text-faint-foreground" : "text-muted-foreground")}>{e.message}</span>
      {e.actor && <span className="text-meta text-faint-foreground">by {e.actor}</span>}
    </li>
  );
}
