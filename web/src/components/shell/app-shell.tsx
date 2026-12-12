import { useEffect, type ReactNode } from "react";
import { useLocation, useNavigate } from "@tanstack/react-router";
import { NavRail } from "./nav-rail";
import { CommandPalette } from "./command-palette";
import { ShortcutsDialog, useShortcutsKey } from "./shortcuts";
import { notificationsKeys } from "@/features/notifications";
import { patientsKeys } from "@/features/patients";
import { resourcesKeys } from "@/features/resources";
import { useServerEvents, type ServerEventKeys } from "@/shared/lib/use-server-events";
import { workflowsKeys } from "@/features/workflows";
import { federatedKeys } from "@/features/federated";
import { useDepartments } from "@/features/auth";
import { useDepartmentNames } from "@/shared/stores/departments-store";
import { useCanOpen, type Page } from "@/shared/lib/use-can";

const LIVE_KEYS: ServerEventKeys = {
  notification: [notificationsKeys.all],
  resource: [resourcesKeys.all],
  patient: [patientsKeys.all, patientsKeys.records],
  // A training is a workflow run: its node events (fl.* applied, run changes) arrive as "request".
  request: [workflowsKeys.requests, workflowsKeys.all, federatedKeys.all],
};

const GO: Record<string, Page> = { p: "/patients", r: "/resources", a: "/analytics", n: "/network", o: "/surveillance", w: "/workflows", f: "/federated", i: "/assistant", s: "/settings" };

function useGoShortcuts() {
  const navigate = useNavigate();
  const canOpen = useCanOpen();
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
      if (Date.now() - armed < 900 && GO[k] && canOpen(GO[k])) {
        armed = 0;
        navigate({ to: GO[k] });
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [navigate, canOpen]);
}

export function AppShell({ children }: { children: ReactNode }) {
  const { data: departments } = useDepartments();
  const setDepartments = useDepartmentNames((s) => s.set);
  useEffect(() => {
    if (departments) setDepartments(departments);
  }, [departments, setDepartments]);
  useGoShortcuts();
  useShortcutsKey();
  useServerEvents(LIVE_KEYS);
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
