import type { ReactNode } from "react";
import type { Icon } from "@phosphor-icons/react";
import { cx } from "@/lib/cx";
import { Skeleton } from "./feedback";
import { CountUp } from "./count-up";

/** KPI card (Figma: Stat card): icon tile, label, value and a delta chip. */
export function StatCard({ icon: I, label, value, chip, footer, loading, className, children }: { icon: Icon; label: string; value?: ReactNode; chip?: ReactNode; footer?: ReactNode; loading?: boolean; className?: string; children?: ReactNode }) {
  return (
    <div className={cx("flex min-w-0 flex-1 flex-col justify-between gap-5 rounded-card border border-border bg-card p-5 shadow-island transition-shadow hover:shadow-modal", className)}>
      <span className="flex size-8 items-center justify-center rounded-control border border-border bg-card">
        <I size={18} aria-hidden />
      </span>
      <div className="flex items-end justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-0.5">
          <span className="truncate text-body-strong text-muted-foreground">{label}</span>
          {loading ? (
            <Skeleton className="mt-1.5 h-7 w-28" />
          ) : (
            <span className="flex items-center gap-2">
              <span className="text-[24px] font-medium leading-8 tabular-nums">{typeof value === "string" || typeof value === "number" ? <CountUp value={value} /> : value}</span>
              {chip}
            </span>
          )}
          {footer && <span className="text-meta text-faint-foreground">{footer}</span>}
        </div>
        {children}
      </div>
    </div>
  );
}
