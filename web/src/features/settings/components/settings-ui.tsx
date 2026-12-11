import type { ReactNode } from "react";
import { cx } from "@/lib/cx";

/** Settings section card: title, description, rows separated by hairlines. */
export function SettingsCard({ title, description, children, action, className }: { title: string; description?: string; children: ReactNode; action?: ReactNode; className?: string }) {
  return (
    <section className={cx("rounded-card border border-border bg-card shadow-island", className)}>
      <header className="flex items-start justify-between gap-4 border-b border-separator px-6 py-5">
        <div className="flex flex-col gap-0.5">
          <h2 className="text-section">{title}</h2>
          {description && <p className="text-meta text-faint-foreground">{description}</p>}
        </div>
        {action}
      </header>
      <div className="flex flex-col divide-y divide-separator">{children}</div>
    </section>
  );
}

export function SettingRow({ title, hint, children, className }: { title: ReactNode; hint?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <div className={cx("flex items-center justify-between gap-8 px-6 py-4", className)}>
      <div className="flex min-w-0 flex-col gap-0.5">
        <span className="text-body-strong">{title}</span>
        {hint && <span className="text-meta text-faint-foreground">{hint}</span>}
      </div>
      <div className="flex shrink-0 items-center gap-2">{children}</div>
    </div>
  );
}
