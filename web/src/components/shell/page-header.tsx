import type { ReactNode } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Button as AriaButton, DialogTrigger, MenuTrigger } from "react-aria-components";
import { toast } from "sonner";
import {
  BellIcon,
  CaretUpDownIcon,
  CheckIcon,
  ClockCounterClockwiseIcon,
  FlowArrowIcon,
  MagnifyingGlassIcon,
  NotePencilIcon,
  ShareNetworkIcon,
  WarningCircleIcon,
} from "@phosphor-icons/react";
import { Kbd } from "@/components/ui/badges";
import { Menu, MenuItem, Popover } from "@/components/ui/overlays";
import { Skeleton } from "@/components/ui/feedback";
import { deptIcon } from "@/lib/departments";
import { useDepartments } from "@/features/auth";
import { ago } from "@/lib/format";
import { useMarkRead, useNotifications } from "@/hooks/queries";
import { useDepartment, usePalette } from "@/stores/ui";
import { cx } from "@/lib/cx";
import { useT, type MessageKey } from "@/i18n";
import type { DepartmentId, Notification } from "@/mocks/types";

/** Page header (Figma: SAGA/Header): title · ⌘K search · department switcher · notifications. */
export function PageHeader({ title, children, className }: { title: ReactNode; children?: ReactNode; className?: string }) {
  return (
    <header className={cx("mb-6 flex items-center justify-between gap-3 border-b border-border pb-4 md:gap-6", className)}>
      <div className="flex min-w-0 items-center gap-3">
        <h1 className="truncate text-page-title">{title}</h1>
        {children}
      </div>
      <div className="flex shrink-0 items-center gap-2">
        <CommandTrigger />
        <DepartmentSwitcher />
        <NotificationBell />
      </div>
    </header>
  );
}

function CommandTrigger() {
  const t = useT();
  const setOpen = usePalette((s) => s.setOpen);
  return (
    <AriaButton
      onPress={() => setOpen(true)}
      className="hidden h-9 w-[300px] items-center gap-2 rounded-control border border-border bg-card ps-2.5 pe-1.5 text-body text-faint-foreground shadow-field outline-none transition-colors data-[hovered]:border-input data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring lg:flex"
    >
      <MagnifyingGlassIcon size={16} aria-hidden />
      <span className="flex-1 truncate text-start">{t("header.search")}</span>
      <Kbd>⌘K</Kbd>
    </AriaButton>
  );
}

function DepartmentSwitcher() {
  const t = useT();
  const { dept, setDept } = useDepartment();
  const { data: departments = [] } = useDepartments();
  const deptName = (id: string) => departments.find((d) => d.id === id)?.name ?? id;
  const Icon = deptIcon(dept);
  return (
    <MenuTrigger>
      <AriaButton
        aria-label={t("header.switchDept")}
        className="flex h-9 items-center gap-2 rounded-control border border-border bg-card ps-1.5 pe-2.5 shadow-field outline-none transition-colors data-[hovered]:border-input data-[pressed]:bg-muted data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring"
      >
        <span className="flex size-6 items-center justify-center rounded-[5px] bg-primary text-primary-foreground">
          <Icon size={14} weight="bold" />
        </span>
        <span className="hidden text-body-strong sm:inline">{deptName(dept)}</span>
        <span className="hidden size-[3px] rounded-full bg-faint-foreground xl:block" aria-hidden />
        <span className="hidden text-body text-faint-foreground xl:inline">CHU Alger</span>
        <CaretUpDownIcon size={14} className="text-faint-foreground" />
      </AriaButton>
      <Popover placement="bottom end" className="w-72">
        <div className="px-3 pb-1 pt-3 text-label text-faint-foreground">{t("header.departments", { hospital: "CHU Alger" })}</div>
        <Menu
          aria-label="Departments"
          onAction={(k) => {
            setDept(k as DepartmentId);
            toast(t("header.nowViewing", { dept: deptName(k as DepartmentId) }), { description: t("header.scoped") });
          }}
        >
          {departments.map((d) => {
            const I = deptIcon(d.id);
            return (
              <MenuItem key={d.id} id={d.id} textValue={d.name}>
                <span className="flex items-center gap-2.5">
                  <span className={cx("flex size-6 items-center justify-center rounded-[5px]", d.id === dept ? "bg-primary text-primary-foreground" : "bg-subtle")}>
                    <I size={14} weight={d.id === dept ? "bold" : "regular"} />
                  </span>
                  <span className="flex flex-col">
                    <span className="text-body-strong">{d.name}</span>
                    <span className="text-meta text-faint-foreground">{d.beds} beds · {d.head}</span>
                  </span>
                  {d.id === dept && <CheckIcon size={14} weight="bold" className="ms-auto" />}
                </span>
              </MenuItem>
            );
          })}
        </Menu>
      </Popover>
    </MenuTrigger>
  );
}

const KIND_ICON = { request: FlowArrowIcon, alert: WarningCircleIcon, record: NotePencilIcon, sync: ShareNetworkIcon, system: ClockCounterClockwiseIcon } as const;

function NotificationBell() {
  const t = useT();
  const { data, isLoading } = useNotifications();
  const mark = useMarkRead();
  const navigate = useNavigate();
  const unread = data?.filter((n) => !n.read).length ?? 0;
  const open = (n: Notification) => {
    mark.mutate([n.id]);
    if (n.href) navigate({ to: n.href });
  };
  return (
    <DialogTrigger>
      <AriaButton aria-label={`${t("header.notifications")}${unread ? `, ${unread} unread` : ""}`} className="relative flex size-9 items-center justify-center rounded-full outline-none transition-colors data-[hovered]:bg-subtle data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring">
        <BellIcon size={20} />
        {unread > 0 && (
          <span className="absolute end-1 top-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-primary px-1 text-micro text-primary-foreground ring-2 ring-background">{unread}</span>
        )}
      </AriaButton>
      <Popover placement="bottom end" className="w-[380px]">
        <div className="flex items-center justify-between px-4 pb-2 pt-3.5">
          <span className="text-section">{t("header.notifications")}</span>
          <AriaButton isDisabled={!unread} onPress={() => mark.mutate(undefined)} className="rounded-control px-2 py-1 text-chip text-muted-foreground outline-none data-[hovered]:bg-subtle data-[disabled]:opacity-40">
            {t("header.markAllRead")}
          </AriaButton>
        </div>
        <ul className="max-h-[420px] overflow-y-auto px-1.5 pb-1.5">
          {isLoading &&
            Array.from({ length: 4 }, (_, i) => (
              <li key={i} className="flex gap-3 px-2.5 py-3">
                <Skeleton className="size-8 rounded-full" />
                <span className="flex flex-1 flex-col gap-2"><Skeleton className="h-3 w-3/4" /><Skeleton className="h-3 w-1/2" /></span>
              </li>
            ))}
          {data?.map((n) => {
            const I = KIND_ICON[n.kind];
            return (
              <li key={n.id}>
                <AriaButton onPress={() => open(n)} className="flex w-full gap-3 rounded-[10px] px-2.5 py-2.5 text-left outline-none data-[hovered]:bg-subtle data-[focus-visible]:bg-subtle">
                  <span className={cx("mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-full", n.kind === "alert" ? "bg-alert-soft text-alert" : "bg-subtle")}>
                    <I size={16} />
                  </span>
                  <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                    <span className={cx("text-body", !n.read && "font-medium")}>{n.title}</span>
                    <span className="line-clamp-2 text-meta text-faint-foreground">{n.body}</span>
                    <span className="text-micro text-faint-foreground">{ago(n.at)}</span>
                  </span>
                  {!n.read && <span className="mt-2 size-2 shrink-0 rounded-full bg-primary" aria-label="Unread" />}
                </AriaButton>
              </li>
            );
          })}
        </ul>
      </Popover>
    </DialogTrigger>
  );
}

/** A translated page title (so route files stay hook-free at the call site). */
export function PageTitle({ k }: { k: MessageKey }) {
  return <>{useT()(k)}</>;
}
