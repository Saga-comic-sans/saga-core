import { useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Dialog, Modal, ModalOverlay } from "react-aria-components";
import {
  ArrowsLeftRightIcon,
  ChatCircleDotsIcon,
  ChartLineUpIcon,
  CloudCheckIcon,
  FileTextIcon,
  FirstAidKitIcon,
  FlowArrowIcon,
  GearIcon,
  KeyboardIcon,
  HospitalIcon,
  MagnifyingGlassIcon,
  MapTrifoldIcon,
  MoonIcon,
  PlusIcon,
  ShareNetworkIcon,
  UsersIcon,
  type Icon,
} from "@phosphor-icons/react";
import { Avatar } from "@/components/ui/avatar";
import { Kbd } from "@/components/ui/badges";
import { Spinner } from "@/components/ui/feedback";
import { useHospitals } from "@/features/settings";
import { toRemoteRequest, useRequestAccess, useSearchHits, type SearchHit } from "@/features/search";
import { useT } from "@/i18n";
import { deptIcon } from "@/lib/departments";
import { useDepartments } from "@/features/auth";
import type { DepartmentId } from "@/mocks/types";
import { useDepartment, usePalette, useTheme } from "@/stores/ui";
import { cx } from "@/lib/cx";
import { useShortcuts } from "./shortcuts";
import { useCan, useCanOpen, type Page } from "@/shared/lib/use-can";

interface Item {
  id: string;
  group: string;
  title: string;
  detail?: string;
  icon?: Icon;
  avatar?: string;
  shortcut?: string;
  run: () => void;
}

const KIND_ICON: Record<SearchHit["kind"], Icon> = { patient: UsersIcon, record: FileTextIcon, hospital: HospitalIcon, remote: HospitalIcon, resource: FirstAidKitIcon, workflow: FlowArrowIcon };

type Gated = Item & { page?: Page };
const PAGES: Page[] = ["/patients", "/resources", "/analytics", "/network", "/workflows", "/assistant", "/settings"];

export function CommandPalette() {
  const { open, setOpen } = usePalette();
  const [q, setQ] = useState("");
  const [active, setActive] = useState(0);
  const [mode, setMode] = useState<"root" | "departments">("root");
  const { dept, setDept } = useDepartment();
  const { theme, setTheme } = useTheme();
  const navigate = useNavigate();
  const t = useT();
  const { hits, isFetching, isError: searchError } = useSearchHits(q, dept);
  const requestAccess = useRequestAccess({
    title: t("search.requested"),
    queued: (hospital) => t("search.requestedQueued", { hospital }),
    pending: (hospital) => t("search.requestedPending", { hospital }),
    error: t("search.requestError"),
  });
  const { data: hospitals } = useHospitals();
  const { data: departments = [] } = useDepartments();
  const can = useCan();
  const canOpen = useCanOpen();
  const canCreatePatient = can("create", "patient");
  const allowed = PAGES.filter(canOpen).join(" ");
  const listRef = useRef<HTMLDivElement>(null);
  const reachable = hospitals ? hospitals.filter((h) => h.status !== "offline").length - 1 : 0;

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setOpen(!usePalette.getState().open);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [setOpen]);

  useEffect(() => {
    if (!open) {
      setQ("");
      setMode("root");
    }
  }, [open]);

  const go = (to: string) => () => {
    setOpen(false);
    navigate({ to });
  };

  const items: Item[] = useMemo(() => {
    if (mode === "departments") {
      return departments.map((d) => ({
        id: d.id,
        group: "Switch department",
        title: d.name,
        detail: `${d.beds} beds · ${d.head}`,
        icon: deptIcon(d.id),
        shortcut: d.id === dept ? "current" : undefined,
        run: () => {
          setDept(d.id as DepartmentId);
          setOpen(false);
        },
      }));
    }
    const actions: Gated[] = [
      { id: "new-patient", group: "Actions", title: "New patient", icon: PlusIcon, shortcut: "N", run: () => { setOpen(false); navigate({ to: "/patients", search: { new: 1 } }); } },
      { id: "switch", group: "Actions", title: "Switch department…", icon: ArrowsLeftRightIcon, shortcut: "D", run: () => { setMode("departments"); setQ(""); setActive(0); } },
      { page: "/workflows", id: "launch", group: "Actions", title: "Launch workflow…", icon: FlowArrowIcon, shortcut: "W", run: go("/workflows") },
      { id: "keys", group: "Actions", title: "Keyboard shortcuts", icon: KeyboardIcon, shortcut: "?", run: () => { setOpen(false); useShortcuts.getState().setOpen(true); } },
      { id: "theme", group: "Actions", title: theme === "dark" ? "Switch to light mode" : "Switch to dark mode", icon: MoonIcon, run: () => { setTheme(theme === "dark" ? "light" : "dark"); setOpen(false); } },
    ];
    const pages: Gated[] = [
      { page: "/patients", id: "p-patients", group: "Go to", title: "Patients", icon: UsersIcon, run: go("/patients") },
      { page: "/resources", id: "p-resources", group: "Go to", title: "Resources", icon: FirstAidKitIcon, run: go("/resources") },
      { page: "/analytics", id: "p-analytics", group: "Go to", title: "Analytics", icon: ChartLineUpIcon, run: go("/analytics") },
      { page: "/network", id: "p-network", group: "Go to", title: "Network map", icon: MapTrifoldIcon, run: go("/network") },
      { page: "/workflows", id: "p-workflows", group: "Go to", title: "Workflows", icon: ShareNetworkIcon, run: go("/workflows") },
      { page: "/assistant", id: "p-assistant", group: "Go to", title: "Assistant", icon: ChatCircleDotsIcon, run: go("/assistant") },
      { page: "/settings", id: "p-settings", group: "Go to", title: "Settings", icon: GearIcon, run: go("/settings") },
    ];
    const askItem: Item = { id: "ask", group: "Assistant", title: `Ask the assistant: “${q.trim()}”`, icon: ChatCircleDotsIcon, run: () => { setOpen(false); navigate({ to: "/assistant", search: { q: q.trim() } }); } };
    const s = q.toLowerCase().trim();
    const fromSearch: Item[] = (hits ?? []).map((h) => ({
      id: h.id,
      group: h.group,
      title: h.title,
      detail: h.detail,
      icon: h.kind === "patient" ? undefined : KIND_ICON[h.kind],
      avatar: h.kind === "patient" ? h.title : undefined,
      run: () => {
        const request = toRemoteRequest(h, hits ?? []);
        if (!request) return go(h.href)();
        setOpen(false);
        requestAccess.mutate(request);
      },
    }));
    const open = allowed.split(" ");
    const visible = (xs: Gated[]): Item[] =>
      xs.filter((x) => (x.page ? open.includes(x.page) : x.id !== "new-patient" || canCreatePatient));
    const filter = (xs: Item[]) => (s ? xs.filter((x) => x.title.toLowerCase().includes(s)) : xs);
    return [...(s ? fromSearch : []), ...filter(visible(actions)), ...filter(visible(pages)), ...(s.length > 2 && open.includes("/assistant") ? [askItem] : [])];
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hits, q, mode, dept, theme, departments, allowed, canCreatePatient]);

  useEffect(() => setActive(0), [q, mode, hits]);
  useEffect(() => {
    listRef.current?.querySelector(`[data-index="${active}"]`)?.scrollIntoView({ block: "nearest" });
  }, [active]);

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setActive((a) => Math.min(items.length - 1, a + 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setActive((a) => Math.max(0, a - 1));
    } else if (e.key === "Enter") {
      e.preventDefault();
      items[active]?.run();
    } else if (e.key === "Backspace" && !q && mode !== "root") {
      setMode("root");
    }
  };

  let lastGroup = "";
  return (
    <ModalOverlay isOpen={open} onOpenChange={setOpen} isDismissable className="fixed inset-0 z-50 flex items-start justify-center bg-foreground/25 px-4 pt-[12vh] data-[entering]:animate-fade-in">
      <Modal className="w-full max-w-[620px] outline-none data-[entering]:animate-fade-up">
        <Dialog aria-label="Command palette" className="glass-strong glass-specular flex max-h-[min(600px,76vh)] flex-col overflow-hidden rounded-[22px] outline-none">
          <div className="flex h-[54px] shrink-0 items-center gap-2.5 border-b border-separator pl-4 pr-3">
            {isFetching ? <Spinner size={18} /> : <MagnifyingGlassIcon size={18} className="text-muted-foreground" />}
            <input
              autoFocus
              value={q}
              onChange={(e) => setQ(e.target.value)}
              onKeyDown={onKeyDown}
              placeholder={mode === "departments" ? "Find a department…" : t("search.placeholder")}
              aria-label="Search"
              className="h-full min-w-0 flex-1 bg-transparent text-[15px] outline-none placeholder:text-faint-foreground"
            />
            <span className="flex h-6 items-center gap-1.5 rounded-control bg-subtle px-2 text-chip text-muted-foreground">
              <ShareNetworkIcon size={12} /> All hospitals
            </span>
            <Kbd>esc</Kbd>
          </div>
          <div ref={listRef} role="listbox" aria-label="Results" className="flex-1 overflow-y-auto p-1.5">
            {searchError && <div role="alert" className="px-2.5 py-2 text-meta text-muted-foreground">{t("search.error")}</div>}
            {items.length === 0 && (
              <div className="flex min-h-28 flex-col items-center justify-center gap-1 text-center">
                <span className="text-body-strong">No results for “{q}”</span>
                <span className="text-meta text-faint-foreground">Try an MRN, a CNAS number or a hospital name.</span>
              </div>
            )}
            {items.map((it, i) => {
              const header = it.group !== lastGroup;
              lastGroup = it.group;
              const I = it.icon;
              return (
                <div key={`${it.group}-${it.id}`}>
                  {header && <div className="px-2.5 pb-1 pt-2.5 text-chip text-faint-foreground">{it.group}</div>}
                  <div
                    role="option"
                    aria-selected={i === active}
                    data-index={i}
                    onMouseMove={() => setActive(i)}
                    onClick={it.run}
                    className={cx("flex h-10 cursor-default items-center gap-3 rounded-[10px] px-2.5", i === active && "bg-foreground/[0.06]")}
                  >
                    {it.avatar ? <Avatar name={it.avatar} size="xs" /> : I ? <I size={18} className="text-muted-foreground" /> : null}
                    <span className="truncate text-body">{it.title}</span>
                    {it.detail && <span className="ml-auto truncate pl-4 text-meta text-faint-foreground">{it.detail}</span>}
                    {it.shortcut && <Kbd className={cx(!it.detail && "ml-auto")}>{it.shortcut}</Kbd>}
                    {i === active && !it.shortcut && <Kbd className={cx(!it.detail && "ml-auto")}>↵</Kbd>}
                  </div>
                </div>
              );
            })}
          </div>
          <div className="flex h-10 shrink-0 items-center justify-between border-t border-separator px-3.5 text-meta text-faint-foreground">
            <span className="flex items-center gap-3">
              <span className="flex items-center gap-1.5"><Kbd>↑↓</Kbd> Navigate</span>
              <span className="flex items-center gap-1.5"><Kbd>↵</Kbd> Open</span>
              {mode !== "root" && <span className="flex items-center gap-1.5"><Kbd>⌫</Kbd> Back</span>}
            </span>
            <span className="flex items-center gap-1.5">
              <CloudCheckIcon size={14} className="text-primary" /> {hospitals ? t("search.reachable", { n: reachable, total: hospitals.length - 1 }) : "…"}
            </span>
          </div>
        </Dialog>
      </Modal>
    </ModalOverlay>
  );
}
