import type { HTMLAttributes, ReactNode } from "react";
import { cx } from "@/lib/cx";

/** 30 px card: same curve as the nav capsule (DESIGN.md §4). */
export function Card({ className, ...props }: HTMLAttributes<HTMLDivElement>) {
  return <div {...props} className={cx("rounded-card border border-border bg-card shadow-island", className)} />;
}

export function CardHeader({
  title,
  description,
  action,
  className,
}: {
  title: ReactNode;
  description?: ReactNode;
  action?: ReactNode;
  className?: string;
}) {
  return (
    <div className={cx("flex items-start justify-between gap-4", className)}>
      <div className="flex min-w-0 flex-col gap-0.5">
        <h2 className="text-section">{title}</h2>
        {description && <p className="text-meta text-faint-foreground">{description}</p>}
      </div>
      {action && <div className="flex shrink-0 items-center gap-2">{action}</div>}
    </div>
  );
}

/** Small uppercase label used inside documents and panels. */
export function SectionLabel({ children, className }: { children: ReactNode; className?: string }) {
  return <h3 className={cx("text-label text-faint-foreground", className)}>{children}</h3>;
}
