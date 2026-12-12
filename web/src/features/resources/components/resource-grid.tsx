import { useState } from "react";
import { Focusable, MenuTrigger } from "react-aria-components";
import { toast } from "sonner";
import { CaretDownIcon, CaretRightIcon, DotsThreeIcon, HandArrowDownIcon, HandArrowUpIcon, NotePencilIcon, PackageIcon, ShareNetworkIcon, WrenchIcon } from "@phosphor-icons/react";
import { IconButton } from "@/components/ui/button";
import { StatusDot } from "@/components/ui/badges";
import { Checkbox, Switch } from "@/components/ui/fields";
import { Button } from "@/components/ui/button";
import { EmptyState, Meter, Skeleton } from "@/components/ui/feedback";
import { Menu, MenuItem, Popover, Tooltip } from "@/components/ui/overlays";
import { ago } from "@/lib/format";
import { cx } from "@/lib/cx";
import { useT, type MessageKey } from "@/i18n";
import { useReturnLoan, useSetShared, useUpdateResource } from "../api/mutations";
import { isStock } from "../api/mappers";
import { RESOURCE_ICON, RESOURCE_STATUS } from "../lib/resources";
import type { Resource } from "../types";
import { useCan } from "@/shared/lib/use-can";

const COLS: (MessageKey | "")[] = ["", "resources.col.resource", "resources.col.id", "resources.col.location", "resources.col.status", "resources.col.availability", "resources.col.shared", "resources.col.updated", ""];
const W = [40, undefined, 130, 190, 140, 230, 100, 130, 48];

export function ResourceGrid({ items, loading, dept, onEditStock, onLend, onClearFilters }: { items: Resource[] | undefined; loading: boolean; dept: string; onEditStock: (r: Resource) => void; onLend: (r: Resource) => void; onClearFilters?: () => void }) {
  const t = useT();
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set(["Pharmacy"]));
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const groups = new Map<string, Resource[]>();
  for (const r of items ?? []) groups.set(r.group, [...(groups.get(r.group) ?? []), r]);

  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-[1100px] border-separate border-spacing-0 text-start">
        <thead>
          <tr className="h-10 bg-muted">
            {COLS.map((c, i) => (
              <th key={i} scope="col" style={{ width: W[i] }} className={cx("whitespace-nowrap border-b border-border px-3 text-body-strong font-medium text-muted-foreground", i === 0 && "ps-4")}>
                {c && t(c)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {loading &&
            Array.from({ length: 9 }, (_, i) => (
              <tr key={i} className="h-[52px]">
                <td className="border-b border-separator ps-4"><Skeleton className="size-4" /></td>
                <td className="border-b border-separator px-3"><span className="flex items-center gap-2.5"><Skeleton className="size-7 rounded-control" /><span className="flex flex-col gap-1.5"><Skeleton className="h-3 w-40" /><Skeleton className="h-2.5 w-28" /></span></span></td>
                {Array.from({ length: 7 }, (_, j) => <td key={j} className="border-b border-separator px-3"><Skeleton className={cx("h-3", j === 3 ? "w-36" : "w-16")} /></td>)}
              </tr>
            ))}
          {!loading && items?.length === 0 && (
            <tr>
              <td colSpan={9}>
                {onClearFilters ? (
                  <EmptyState icon={PackageIcon} title={t("resources.empty.filteredTitle")} description={t("resources.empty.filteredBody")} action={<Button onPress={onClearFilters}>{t("resources.empty.clear")}</Button>} />
                ) : (
                  <EmptyState icon={PackageIcon} title={t("resources.empty.title")} description={t("resources.empty.body")} />
                )}
              </td>
            </tr>
          )}
          {[...groups.entries()].map(([g, rows]) => {
            const open = !collapsed.has(g);
            const busy = rows.filter((r) => r.status === "in-use" || r.status === "low").length;
            const pct = Math.round((busy / rows.length) * 100);
            const I = RESOURCE_ICON[rows[0].type];
            const lowCount = rows.filter((r) => r.status === "low").length;
            return [
              <tr key={g} className="h-11 bg-background">
                <td colSpan={9} className="border-b border-border px-0">
                  <button
                    type="button"
                    aria-expanded={open}
                    onClick={() => setCollapsed((s) => { const n = new Set(s); if (open) n.add(g); else n.delete(g); return n; })}
                    className="flex h-11 w-full items-center gap-2.5 px-4 text-start outline-none hover:bg-muted focus-visible:bg-muted"
                  >
                    {open ? <CaretDownIcon size={14} className="text-muted-foreground" /> : <CaretRightIcon size={14} className="text-muted-foreground rtl:-scale-x-100" />}
                    <I size={16} />
                    <span className="text-section">{g}</span>
                    <span className="rounded-full bg-subtle px-1.5 text-micro leading-[18px] text-muted-foreground">{rows.length}</span>
                    <span className="ms-auto flex items-center gap-3">
                      <Meter value={pct} tone={lowCount ? "critical" : "default"} className="w-28" label={t("resources.group.inUse", { group: g })} />
                      <span className="w-56 text-end text-meta text-muted-foreground">
                        {isStock(rows[0])
                          ? lowCount ? t("resources.group.below", { n: lowCount }) : t("resources.group.allAbove")
                          : t("resources.group.busyFree", { busy, free: rows.length - busy })}
                      </span>
                    </span>
                  </button>
                </td>
              </tr>,
              ...(open ? rows : []).map((r) => <Row key={r.id} r={r} dept={dept} selected={selected.has(r.id)} onSelect={(on) => setSelected((s) => { const n = new Set(s); if (on) n.add(r.id); else n.delete(r.id); return n; })} onEditStock={onEditStock} onLend={onLend} />),
            ];
          })}
        </tbody>
      </table>
    </div>
  );
}

function Row({ r, dept, selected, onSelect, onEditStock, onLend }: { r: Resource; dept: string; selected: boolean; onSelect: (on: boolean) => void; onEditStock: (r: Resource) => void; onLend: (r: Resource) => void }) {
  const giveBack = useReturnLoan();
  const t = useT();
  const share = useSetShared(dept);
  const update = useUpdateResource();
  const st = RESOURCE_STATUS[r.status];
  const I = RESOURCE_ICON[r.type];
  const stock = isStock(r);
  const can = useCan();
  const cannotShare = r.status === "low" || r.status === "maintenance" || r.status === "on-loan" || !can("share", "resource", dept, true);
  const toggle = (v: boolean) =>
    share.mutate({ id: r.id, shared: v }, { onSuccess: () => toast.success(t(v ? "resources.toast.offered" : "resources.toast.kept", { name: r.name })) });
  const shareSwitch = <Switch aria-label={t("resources.share.aria", { name: r.name })} isSelected={r.shared} isDisabled={cannotShare} onChange={toggle} />;
  return (
    <tr className={cx("h-[52px] transition-colors", selected ? "bg-subtle" : "hover:bg-muted")}>
      <td className="border-b border-separator ps-4"><Checkbox aria-label={t("resources.select", { name: r.name })} isSelected={selected} onChange={onSelect} /></td>
      <td className="border-b border-separator px-3">
        <span className="flex items-center gap-2.5">
          <span className="flex size-7 items-center justify-center rounded-control bg-subtle"><I size={16} /></span>
          <span className="flex min-w-0 flex-col">
            <span className="truncate text-body-strong">{r.name}</span>
            <span className="truncate text-meta text-faint-foreground">{r.sub}</span>
          </span>
        </span>
      </td>
      <td className="whitespace-nowrap border-b border-separator px-3 text-mono text-muted-foreground">{r.code}</td>
      <td className="whitespace-nowrap border-b border-separator px-3 text-body">{r.location}</td>
      <td className="whitespace-nowrap border-b border-separator px-3"><StatusDot tone={st.tone}>{t(st.label)}</StatusDot></td>
      <td className="border-b border-separator px-3">
        <span className="flex items-center gap-2.5">
          <Meter value={r.level} tone={r.status === "low" ? "critical" : "default"} className="w-28" label={t("resources.level", { name: r.name })} />
          <span className="whitespace-nowrap text-meta text-muted-foreground">{r.levelLabel}</span>
        </span>
      </td>
      <td className="border-b border-separator px-3">
        {cannotShare ? (
          <Tooltip content={t("resources.share.unavailable")}>
            <Focusable>
              <span role="group" tabIndex={0} aria-label={t("resources.share.unavailable")} className="inline-flex rounded-control outline-none focus-visible:outline-2 focus-visible:outline-ring">{shareSwitch}</span>
            </Focusable>
          </Tooltip>
        ) : (
          shareSwitch
        )}
      </td>
      <td className="whitespace-nowrap border-b border-separator px-3 text-body text-muted-foreground">{ago(r.updatedAt)}</td>
      <td className="border-b border-separator pe-3 text-end">
        <MenuTrigger>
          <IconButton icon={DotsThreeIcon} aria-label={t("resources.actions.aria", { name: r.name })} size="sm" iconClassName="text-faint-foreground" />
          <Popover placement="bottom end" className="w-56">
            <Menu
              aria-label={t("resources.actions.menu")}
              onAction={(k) => {
                if (k === "stock") onEditStock(r);
                if (k === "maintenance")
                  update.mutate({ id: r.id, version: r.version, patch: { status: "maintenance", sub: t("resources.sub.maintenance") } }, { onSuccess: () => toast(t("resources.toast.maintenance"), { description: r.name }) });
                if (k === "free")
                  update.mutate({ id: r.id, version: r.version, patch: { status: "available", sub: t("resources.sub.ready") } }, { onSuccess: () => toast.success(t("resources.toast.available", { name: r.name })) });
                if (k === "share") toggle(!r.shared);
                if (k === "lend") onLend(r);
                if (k === "return" && r.loanId) giveBack.mutate(r.loanId);
              }}
            >
              {stock && <MenuItem id="stock" icon={NotePencilIcon}>{t("resources.actions.stock")}</MenuItem>}
              {!stock && r.status !== "available" && r.status !== "on-loan" && <MenuItem id="free" icon={NotePencilIcon}>{t("resources.actions.free")}</MenuItem>}
              {r.type === "equipment" && r.status !== "on-loan" && <MenuItem id="maintenance" icon={WrenchIcon}>{t("resources.actions.maintenance")}</MenuItem>}
              {canLend(r) && <MenuItem id="lend" icon={HandArrowUpIcon}>{t("resources.actions.lend")}</MenuItem>}
              {r.loanId && <MenuItem id="return" icon={HandArrowDownIcon}>{t("resources.actions.return")}</MenuItem>}
              {cannotShare ? (
                <MenuItem id="share-unavailable" icon={ShareNetworkIcon} isDisabled>{t("resources.share.unavailableShort")}</MenuItem>
              ) : (
                <MenuItem id="share" icon={ShareNetworkIcon}>{t(r.shared ? "resources.actions.unshare" : "resources.actions.share")}</MenuItem>
              )}
            </Menu>
          </Popover>
        </MenuTrigger>
      </td>
    </tr>
  );
}

/** Units are lent when free; stock while some is left. */
const canLend = (r: Resource) =>
  r.type === "blood" || r.type === "pharmacy" ? (r.quantity ?? 0) > 0 : r.status === "available" || r.status === "ready";
