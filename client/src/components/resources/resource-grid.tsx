import { useState } from "react";
import { MenuTrigger } from "react-aria-components";
import { toast } from "sonner";
import { CaretDownIcon, CaretRightIcon, DotsThreeIcon, NotePencilIcon, PackageIcon, ShareNetworkIcon, WrenchIcon } from "@phosphor-icons/react";
import { IconButton } from "@/components/ui/button";
import { StatusDot } from "@/components/ui/badges";
import { Checkbox, Switch } from "@/components/ui/fields";
import { EmptyState, Meter, Skeleton } from "@/components/ui/feedback";
import { Menu, MenuItem, Popover } from "@/components/ui/overlays";
import { useSetShared, useUpdateResource } from "@/hooks/queries";
import { RESOURCE_ICON, RESOURCE_STATUS } from "@/lib/resources";
import { ago } from "@/lib/format";
import { cx } from "@/lib/cx";
import type { DepartmentId, Resource } from "@/mocks/types";

const COLS = ["", "Resource", "ID", "Location", "Status", "Availability", "Shared", "Updated", ""];
const W = [40, undefined, 130, 190, 140, 230, 100, 130, 48];

/** Grouped resource grid (Figma: Resources). Groups collapse; stock can be shared with the network. */
export function ResourceGrid({ items, loading, dept, onEditStock }: { items: Resource[] | undefined; loading: boolean; dept: DepartmentId; onEditStock: (r: Resource) => void }) {
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set(["Pharmacy"]));
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const groups = new Map<string, Resource[]>();
  for (const r of items ?? []) groups.set(r.group, [...(groups.get(r.group) ?? []), r]);

  return (
    <div className="overflow-x-auto">
      <table className="w-full min-w-[1100px] border-separate border-spacing-0 text-left">
        <thead>
          <tr className="h-10 bg-muted">
            {COLS.map((c, i) => (
              <th key={i} scope="col" style={{ width: W[i] }} className={cx("whitespace-nowrap border-b border-border px-3 text-body-strong font-medium text-muted-foreground", i === 0 && "pl-4")}>
                {c}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {loading &&
            Array.from({ length: 9 }, (_, i) => (
              <tr key={i} className="h-[52px]">
                <td className="border-b border-separator pl-4"><Skeleton className="size-4" /></td>
                <td className="border-b border-separator px-3"><span className="flex items-center gap-2.5"><Skeleton className="size-7 rounded-control" /><span className="flex flex-col gap-1.5"><Skeleton className="h-3 w-40" /><Skeleton className="h-2.5 w-28" /></span></span></td>
                {Array.from({ length: 7 }, (_, j) => <td key={j} className="border-b border-separator px-3"><Skeleton className={cx("h-3", j === 3 ? "w-36" : "w-16")} /></td>)}
              </tr>
            ))}
          {!loading && items?.length === 0 && (
            <tr><td colSpan={9}><EmptyState icon={PackageIcon} title="Nothing here" description="No resource of this kind in the department. Add one or ask the network." /></td></tr>
          )}
          {[...groups.entries()].map(([g, rows]) => {
            const open = !collapsed.has(g);
            const busy = rows.filter((r) => r.status === "in-use" || r.status === "low").length;
            const pct = Math.round((busy / rows.length) * 100);
            const I = RESOURCE_ICON[rows[0].type];
            const low = rows.some((r) => r.status === "low");
            return [
              <tr key={g} className="h-11 bg-background">
                <td colSpan={9} className="border-b border-border px-0">
                  <button
                    type="button"
                    aria-expanded={open}
                    onClick={() => setCollapsed((s) => { const n = new Set(s); open ? n.add(g) : n.delete(g); return n; })}
                    className="flex h-11 w-full items-center gap-2.5 px-4 text-left outline-none hover:bg-muted focus-visible:bg-muted"
                  >
                    {open ? <CaretDownIcon size={14} className="text-muted-foreground" /> : <CaretRightIcon size={14} className="text-muted-foreground" />}
                    <I size={16} />
                    <span className="text-section">{g}</span>
                    <span className="rounded-full bg-subtle px-1.5 text-micro leading-[18px] text-muted-foreground">{rows.length}</span>
                    <span className="ml-auto flex items-center gap-3">
                      <Meter value={pct} tone={low ? "critical" : "default"} className="w-28" label={`${g} in use`} />
                      <span className="w-56 text-right text-meta text-muted-foreground">
                        {rows[0].type === "blood" || rows[0].type === "pharmacy"
                          ? low ? `${rows.filter((r) => r.status === "low").length} below safety stock` : "All above safety stock"
                          : `${busy} in use · ${rows.length - busy} free`}
                      </span>
                    </span>
                  </button>
                </td>
              </tr>,
              ...(open ? rows : []).map((r) => <Row key={r.id} r={r} dept={dept} selected={selected.has(r.id)} onSelect={(on) => setSelected((s) => { const n = new Set(s); on ? n.add(r.id) : n.delete(r.id); return n; })} onEditStock={onEditStock} />),
            ];
          })}
        </tbody>
      </table>
    </div>
  );
}

function Row({ r, dept, selected, onSelect, onEditStock }: { r: Resource; dept: DepartmentId; selected: boolean; onSelect: (on: boolean) => void; onEditStock: (r: Resource) => void }) {
  const share = useSetShared(dept);
  const update = useUpdateResource(dept);
  const st = RESOURCE_STATUS[r.status];
  const I = RESOURCE_ICON[r.type];
  const stock = r.type === "blood" || r.type === "pharmacy";
  return (
    <tr className={cx("h-[52px] transition-colors", selected ? "bg-subtle" : "hover:bg-muted")}>
      <td className="border-b border-separator pl-4"><Checkbox aria-label={`Select ${r.name}`} isSelected={selected} onChange={onSelect} /></td>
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
      <td className="whitespace-nowrap border-b border-separator px-3"><StatusDot tone={st.tone}>{st.label}</StatusDot></td>
      <td className="border-b border-separator px-3">
        <span className="flex items-center gap-2.5">
          <Meter value={r.level} tone={r.status === "low" ? "critical" : "default"} className="w-28" label={`${r.name} level`} />
          <span className="whitespace-nowrap text-meta text-muted-foreground">{r.levelLabel}</span>
        </span>
      </td>
      <td className="border-b border-separator px-3">
        <Switch aria-label={`Share ${r.name} with the network`} isSelected={r.shared} isDisabled={r.status === "low" || r.status === "maintenance"} onChange={(v) => share.mutate({ id: r.id, shared: v }, { onSuccess: () => toast.success(v ? `${r.name} offered to the network` : `${r.name} kept on this hospital`) })} />
      </td>
      <td className="whitespace-nowrap border-b border-separator px-3 text-body text-muted-foreground">{ago(r.updatedAt)}</td>
      <td className="border-b border-separator pr-3 text-right">
        <MenuTrigger>
          <IconButton icon={DotsThreeIcon} aria-label={`Actions for ${r.name}`} size="sm" iconClassName="text-faint-foreground" />
          <Popover placement="bottom end" className="w-56">
            <Menu
              aria-label="Resource actions"
              onAction={(k) => {
                if (k === "stock") onEditStock(r);
                if (k === "maintenance") update.mutate({ id: r.id, patch: { status: "maintenance", sub: "Sent to the biomedical team" } }, { onSuccess: () => toast("Marked for maintenance", { description: r.name }) });
                if (k === "free") update.mutate({ id: r.id, patch: { status: "available", sub: "Cleaned and ready" } }, { onSuccess: () => toast.success(`${r.name} is available`) });
                if (k === "share") share.mutate({ id: r.id, shared: !r.shared });
              }}
            >
              {stock && <MenuItem id="stock" icon={NotePencilIcon}>Update stock</MenuItem>}
              {!stock && r.status !== "available" && <MenuItem id="free" icon={NotePencilIcon}>Mark available</MenuItem>}
              {r.type === "equipment" && <MenuItem id="maintenance" icon={WrenchIcon}>Send to maintenance</MenuItem>}
              <MenuItem id="share" icon={ShareNetworkIcon} isDisabled={r.status === "low"}>{r.shared ? "Stop sharing" : "Offer to the network"}</MenuItem>
            </Menu>
          </Popover>
        </MenuTrigger>
      </td>
    </tr>
  );
}
