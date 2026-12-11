import type { ReactNode } from "react";
import { Toaster as Sonner } from "sonner";
import { ArrowClockwiseIcon, WarningCircleIcon, type Icon } from "@phosphor-icons/react";
import { cx } from "@/lib/cx";
import { Button } from "./button";

export function Skeleton({ className }: { className?: string }) {
  return <span aria-hidden className={cx("skeleton block h-4", className)} />;
}

/** Skeleton text lines with natural, uneven widths. */
export function SkeletonLines({ lines = 3, className }: { lines?: number; className?: string }) {
  const widths = ["w-11/12", "w-4/5", "w-3/5", "w-10/12", "w-2/3"];
  return (
    <span aria-hidden className={cx("flex flex-col gap-2", className)}>
      {Array.from({ length: lines }, (_, i) => (
        <Skeleton key={i} className={cx("h-3", widths[i % widths.length])} />
      ))}
    </span>
  );
}

export function Spinner({ size = 16, className }: { size?: number; className?: string }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" className={cx("animate-spin", className)} role="status" aria-label="Loading">
      <circle cx="12" cy="12" r="9" fill="none" stroke="var(--input)" strokeWidth="3" />
      <path d="M21 12a9 9 0 0 0-9-9" fill="none" stroke="var(--foreground)" strokeWidth="3" strokeLinecap="round" />
    </svg>
  );
}

/** A level within a known range (Board UI meter). `critical` uses the alert red. */
export function Meter({ value, max = 100, tone = "default", className, label }: { value: number; max?: number; tone?: "default" | "good" | "critical"; className?: string; label?: string }) {
  const pct = Math.max(0, Math.min(100, (value / max) * 100));
  return (
    <span role="meter" aria-valuenow={value} aria-valuemin={0} aria-valuemax={max} aria-label={label} className={cx("block h-1.5 w-full overflow-hidden rounded-full bg-subtle", className)}>
      <span
        className={cx("block h-full rounded-full transition-[width] duration-500 ease-out", tone === "critical" ? "bg-alert" : tone === "good" ? "bg-primary" : "bg-foreground")}
        style={{ width: `${pct}%` }}
      />
    </span>
  );
}

export function EmptyState({ icon: I, title, description, action, className }: { icon: Icon; title: string; description?: string; action?: ReactNode; className?: string }) {
  return (
    <div className={cx("flex flex-col items-center justify-center gap-3 px-6 py-14 text-center", className)}>
      <span className="flex size-11 items-center justify-center rounded-full bg-subtle">
        <I size={20} className="text-muted-foreground" aria-hidden />
      </span>
      <div className="flex max-w-sm flex-col gap-1">
        <p className="text-body-strong">{title}</p>
        {description && <p className="text-meta text-faint-foreground">{description}</p>}
      </div>
      {action}
    </div>
  );
}

export function ErrorState({ title = "Could not load this", description, onRetry, className }: { title?: string; description?: string; onRetry?: () => void; className?: string }) {
  return (
    <EmptyState
      className={className}
      icon={WarningCircleIcon}
      title={title}
      description={description ?? "The node did not answer. Your data is safe on this hospital; try again."}
      action={onRetry && <Button size="sm" icon={ArrowClockwiseIcon} onPress={onRetry}>Retry</Button>}
    />
  );
}

export function Toaster() {
  return (
    <Sonner
      position="bottom-right"
      gap={8}
      toastOptions={{
        unstyled: true,
        classNames: {
          toast: "glass-strong flex w-[360px] items-start gap-3 rounded-panel px-4 py-3 text-body text-foreground",
          title: "text-body-strong",
          description: "text-meta text-faint-foreground",
          actionButton: "ml-auto rounded-control bg-primary px-2.5 py-1 text-chip text-primary-foreground",
          icon: "mt-0.5",
        },
      }}
    />
  );
}
