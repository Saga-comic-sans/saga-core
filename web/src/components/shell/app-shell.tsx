import { useEffect, type ReactNode } from "react";
import { useLocation, useNavigate } from "@tanstack/react-router";
import { NavRail } from "./nav-rail";
import { CommandPalette } from "./command-palette";
import { ShortcutsDialog, useShortcutsKey } from "./shortcuts";

const GO: Record<string, string> = { p: "/patients", r: "/resources", a: "/analytics", n: "/network", o: "/surveillance", w: "/workflows", i: "/assistant", s: "/settings" };

/** "G then P" style shortcuts, ignored while typing. */
function useGoShortcuts() {
  const navigate = useNavigate();
  useEffect(() => {
    let armed = 0;
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement;
      if (e.metaKey || e.ctrlKey || e.altKey || t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName)) return;
      const k = e.key.toLowerCase();
      if (k === "g") {
        armed = Date.now();
        return;
      }
      if (Date.now() - armed < 900 && GO[k]) {
        armed = 0;
        navigate({ to: GO[k] });
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [navigate]);
}

/** Floating glass nav rail on the left, page on the right (Figma: SAGA / App shell). */
export function AppShell({ children }: { children: ReactNode }) {
  useGoShortcuts();
  useShortcutsKey();
  // Re-key on the page (not its search params) so each page eases in once when you arrive.
  const page = useLocation({ select: (l) => l.pathname });
  return (
    <div className="min-h-dvh bg-background">
      <NavRail />
      <main key={page} className="px-4 pb-28 pt-4 animate-page-in md:pb-10 md:ps-[106px] md:pe-9 md:pt-6">{children}</main>
      <CommandPalette />
      <ShortcutsDialog />
    </div>
  );
}
