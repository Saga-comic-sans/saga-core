import type { ReactNode } from "react";
import { Button as AriaButton, MenuTrigger } from "react-aria-components";
import { toast } from "sonner";
import { CaretUpDownIcon, CheckIcon, MagnifyingGlassIcon } from "@phosphor-icons/react";
import { Chip, Kbd } from "@/components/ui/badges";
import { Menu, MenuItem, Popover } from "@/components/ui/overlays";
import { deptIcon } from "@/lib/departments";
import { useDepartments } from "@/features/auth";
import { useNodeIdentity } from "@/features/health";
import { NotificationBell } from "@/features/notifications";
import { LiveStatus } from "@/shared/components/common/live-status";
import { useDepartment, usePalette } from "@/stores/ui";
import { cx } from "@/lib/cx";
import { useT, type MessageKey } from "@/i18n";
import type { DepartmentId } from "@/mocks/types";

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
        <LiveStatus />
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
  const { hospital, node } = useNodeIdentity();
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
        {departments.find((d) => d.id === dept)?.closed && <Chip tone="outline">{t("header.closed")}</Chip>}
        <span className="hidden size-[3px] rounded-full bg-faint-foreground xl:block" aria-hidden />
        {hospital && <span className="hidden text-body text-faint-foreground xl:inline">{hospital}</span>}
        <CaretUpDownIcon size={14} className="text-faint-foreground" />
      </AriaButton>
      <Popover placement="bottom end" className="w-72">
        <div className="px-3 pb-1 pt-3 text-label text-faint-foreground">{t("header.departments", { hospital: hospital || node })}</div>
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
                  {d.closed && <Chip tone="outline" className="ms-auto">{t("header.closed")}</Chip>}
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

export function PageTitle({ k }: { k: MessageKey }) {
  return <>{useT()(k)}</>;
}
