import type { ReactNode } from "react";
import { NavRail } from "./nav-rail";

/** Floating glass nav rail on the left, page on the right (Figma: SAGA / App shell). */
export function AppShell({ children }: { children: ReactNode }) {
  return (
    <div className="min-h-dvh bg-background">
      <NavRail />
      <main className="pb-10 pl-[106px] pr-9 pt-6">{children}</main>
    </div>
  );
}
