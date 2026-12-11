import type { ReactNode } from "react";
import { cx } from "@/lib/cx";

/** Keyboard shortcut hint (Board UI kbd). */
export function Kbd({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <kbd
      className={cx(
        "inline-flex h-5 min-w-5 items-center justify-center rounded-[4px] border border-border bg-muted px-1.5 font-sans text-micro text-faint-foreground",
        className,
      )}
    >
      {children}
    </kbd>
  );
}

export type ChipTone = "neutral" | "green" | "alert" | "outline";

const chipTones: Record<ChipTone, string> = {
  neutral: "bg-subtle text-muted-foreground",
  green: "bg-primary text-primary-foreground",
  alert: "bg-alert-soft text-alert",
  outline: "border border-border bg-card text-muted-foreground",
};

/** Pill label. Green is solid with Ink text; there is no tinted green. */
export function Chip({ tone = "neutral", icon, children, className }: { tone?: ChipTone; icon?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <span className={cx("inline-flex h-6 shrink-0 items-center gap-1 rounded-full px-2.5 text-chip whitespace-nowrap", chipTones[tone], className)}>
      {icon}
      {children}
    </span>
  );
}

/** Count pill for tabs and nav (Board UI counter). */
export function Count({ children, active, className }: { children: ReactNode; active?: boolean; className?: string }) {
  return (
    <span
      className={cx(
        "inline-flex h-[18px] min-w-[18px] items-center justify-center rounded-full px-1.5 text-micro tabular-nums",
        active ? "bg-primary text-primary-foreground" : "bg-subtle text-faint-foreground",
        className,
      )}
    >
      {children}
    </span>
  );
}

export type StatusTone = "good" | "attention" | "neutral" | "critical";

const dotTones: Record<StatusTone, string> = {
  good: "bg-primary",
  attention: "bg-foreground",
  neutral: "bg-faint-foreground",
  critical: "bg-alert",
};

/** Status is a dot plus a label, never colour alone (DESIGN.md §2). */
export function StatusDot({ tone, children, className, pulse }: { tone: StatusTone; children?: ReactNode; className?: string; pulse?: boolean }) {
  return (
    <span className={cx("inline-flex items-center gap-1.5 whitespace-nowrap text-body", tone === "critical" && "text-alert", className)}>
      <span className="relative inline-flex size-2 shrink-0">
        {pulse && <span className={cx("absolute inset-0 rounded-full animate-sync-pulse", dotTones[tone])} />}
        <span className={cx("relative size-2 rounded-full", dotTones[tone])} />
      </span>
      {children}
    </span>
  );
}
