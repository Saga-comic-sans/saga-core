import type { ReactNode } from "react";

/** Floating glass nav rail on the left, page on the right (Figma: SAGA / App shell). */
export function AppShell({ children }: { children: ReactNode }) {
  return (
    <div className="min-h-dvh bg-background">
      <main className="pl-[106px] pr-9 pt-6 pb-10">{children}</main>
    </div>
  );
}
