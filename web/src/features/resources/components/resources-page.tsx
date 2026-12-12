import { useMemo, useState } from "react";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { BedIcon, DropIcon, HeartbeatIcon, PlusIcon, ShareNetworkIcon, StackIcon } from "@phosphor-icons/react";
import { PageHeader, PageTitle } from "@/components/shell/page-header";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Chip } from "@/components/ui/badges";
import { SearchField, Select, TextField, fieldClass } from "@/components/ui/fields";
import { Tabs, SegmentedControl } from "@/components/ui/tabs";
import { Dialog } from "@/components/ui/overlays";
import { ErrorState, Skeleton } from "@/components/ui/feedback";
import { StatCard } from "@/components/ui/stat-card";
import { useDepartment } from "@/stores/ui";
import type { DepartmentId } from "@/mocks/types";
import { deptName } from "@/lib/departments";
import { isApiError } from "@/shared/api/errors";
import { useT } from "@/i18n";
import { useLendTargets, useResources } from "../api/queries";
import { useCreateResource, useLendResource, useUpdateResource } from "../api/mutations";
import { countByTab, isStock } from "../api/mappers";
import { RESOURCE_STATUS, RESOURCE_TAB_LABEL } from "../lib/resources";
import { RESOURCE_TABS, type Resource, type ResourceStatus, type ResourceTab, type ResourceType } from "../types";
import { ResourceGrid } from "./resource-grid";
import { useCan } from "@/shared/lib/use-can";

const route = getRouteApi("/_app/resources");

export function ResourcesPage() {
  const t = useT();
  const { dept } = useDepartment();
  const can = useCan();
  const navigate = useNavigate();
  const nav = route.useNavigate();
  const { tab = "all", q = "", status } = route.useSearch();
  const { data, isLoading, isError, refetch } = useResources(dept);
  const [adding, setAdding] = useState(false);
  const [stock, setStock] = useState<Resource | null>(null);
  const [lending, setLending] = useState<Resource | null>(null);

  const filtered = useMemo(() => {
    const needle = q.toLowerCase();
    return data?.items.filter(
      (r) => (tab === "all" || r.type === tab) && (!status || r.status === status) && (!needle || `${r.name} ${r.code} ${r.location}`.toLowerCase().includes(needle)),
    );
  }, [data, tab, status, q]);
  const k = data?.kpis;
  const kLoading = !k && !isError;
  const counts = data && countByTab(data);
  const setSearch = (patch: { tab?: ResourceTab; q?: string; status?: ResourceStatus | undefined }) =>
    nav({ search: (s) => ({ ...s, ...patch }), replace: true });

  return (
    <>
      <PageHeader title={<PageTitle k="nav.resources" />} />
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2 text-body text-muted-foreground">
            {data ? <span>{t("resources.count", { n: data.items.length, dept: deptName(dept) })}</span> : !isError && <Skeleton className="h-4 w-44" />}
            <span className="text-faint-foreground">·</span>
            <ShareNetworkIcon size={16} />
            {k ? <span>{t("resources.sharedLine", { shared: k.shared, loans: k.onLoan })}</span> : isError ? <span>—</span> : <Skeleton className="h-4 w-52" />}
          </div>
          <div className="flex items-center gap-2">
            <Button icon={ShareNetworkIcon} onPress={() => navigate({ to: "/workflows" })}>{t("resources.request")}</Button>
            {can("create", "resource", dept) && <Button variant="primary" icon={PlusIcon} onPress={() => setAdding(true)}>{t("resources.add")}</Button>}
          </div>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 md:gap-4 xl:grid-cols-4">
          <StatCard icon={BedIcon} label={t("resources.kpi.beds")} loading={kLoading} value={k ? `${k.bedsFree} / ${k.bedsTotal}` : "—"} chip={k && k.bedsTotal > 0 && <Chip tone="neutral">{t("resources.kpi.occupied", { pct: Math.round((1 - k.bedsFree / k.bedsTotal) * 100) })}</Chip>} />
          <StatCard icon={HeartbeatIcon} label={t("resources.kpi.ventilators")} loading={kLoading} value={k ? `${k.ventilatorsFree} / ${k.ventilatorsTotal}` : "—"} chip={k && (k.ventilatorsFree < 3 ? <Chip tone="alert">{t("resources.kpi.low")}</Chip> : <Chip tone="neutral">{t("resources.kpi.ok")}</Chip>)} />
          <StatCard icon={DropIcon} label={t("resources.kpi.oNeg")} loading={kLoading} value={k?.oNeg ?? "—"} chip={k && (k.oNeg < k.oNegThreshold ? <Chip tone="alert">{t("resources.kpi.belowStock")}</Chip> : <Chip tone="green">{t("resources.kpi.aboveStock")}</Chip>)} />
          <StatCard icon={ShareNetworkIcon} label={t("resources.kpi.shared")} loading={kLoading} value={k?.shared ?? "—"} chip={k && <Chip tone="neutral">{t("resources.kpi.onLoan", { n: k.onLoan })}</Chip>} />
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <SearchField placeholder={t("resources.search")} value={q} onChange={(v) => setSearch({ q: v || undefined })} className="w-full sm:w-[360px]" />
          <Select
            aria-label={t("resources.col.status")}
            className="w-44"
            selectedKey={status ?? "all"}
            onSelectionChange={(s) => setSearch({ status: s === "all" ? undefined : (String(s) as ResourceStatus) })}
            options={[{ id: "all", label: t("resources.anyStatus") }, ...Object.entries(RESOURCE_STATUS).map(([id, s]) => ({ id, label: t(s.label) }))]}
          />
          <div className="flex-1" />
          <span className="flex items-center gap-1.5 text-meta text-faint-foreground"><StackIcon size={14} /> {t("resources.grouped")}</span>
        </div>

        <Card className="overflow-hidden">
          <div className="border-b border-separator px-4 pt-2">
            <Tabs
              aria-label={t("resources.typeTabs")}
              items={RESOURCE_TABS.map((id) => ({ id, label: t(RESOURCE_TAB_LABEL[id]), count: counts?.[id] ?? "·" }))}
              selectedKey={tab}
              onSelectionChange={(v) => setSearch({ tab: v === "all" ? undefined : (v as ResourceTab) })}
            />
          </div>
          {isError ? <ErrorState title={t("resources.error.title")} onRetry={() => refetch()} /> : <ResourceGrid items={filtered} loading={isLoading} dept={dept} onEditStock={setStock} onLend={setLending} onClearFilters={q || status ? () => setSearch({ q: undefined, status: undefined }) : undefined} />}
        </Card>
      </div>
      <AddResourceDialog isOpen={adding} onOpenChange={setAdding} dept={dept} />
      {stock && <StockDialog resource={stock} onClose={() => setStock(null)} />}
      {lending && <LendDialog resource={lending} onClose={() => setLending(null)} />}
    </>
  );
}

function AddResourceDialog({ isOpen, onOpenChange, dept }: { isOpen: boolean; onOpenChange: (o: boolean) => void; dept: DepartmentId }) {
  const t = useT();
  const create = useCreateResource();
  const [type, setType] = useState<ResourceType>("equipment");
  const [name, setName] = useState("");
  const [location, setLocation] = useState("");
  const [qty, setQty] = useState("");
  const stock = isStock({ type });
  const fields = isApiError(create.error, 422) ? create.error.fields : undefined;
  return (
    <Dialog
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      title={t("resources.add")}
      description={t("resources.addDialog.description", { dept: deptName(dept) })}
      footer={(close) => (
        <>
          <Button variant="ghost" onPress={close}>{t("resources.cancel")}</Button>
          <Button
            variant="primary"
            isDisabled={!name.trim() || !location.trim() || create.isPending}
            onPress={() =>
              create.mutate(
                { name, type, location, quantity: stock ? Number(qty) || 0 : undefined, departmentId: dept },
                { onSuccess: () => { setName(""); setLocation(""); setQty(""); close(); } },
              )
            }
          >
            {create.isPending ? t("resources.adding") : t("resources.add")}
          </Button>
        </>
      )}
    >
      <div className="flex flex-col gap-4">
        <SegmentedControl
          aria-label={t("resources.addDialog.type")}
          value={type}
          onChange={(v) => setType(v as ResourceType)}
          items={[{ id: "bed", label: t("resources.type.bed") }, { id: "equipment", label: t("resources.type.equipment") }, { id: "blood", label: t("resources.type.blood") }, { id: "pharmacy", label: t("resources.type.pharmacy") }]}
          className="w-full"
        />
        <TextField label={t("resources.addDialog.name")} value={name} onChange={setName} autoFocus errorMessage={fields?.name} isInvalid={!!fields?.name} />
        <TextField label={t("resources.col.location")} value={location} onChange={setLocation} errorMessage={fields?.location} isInvalid={!!fields?.location} />
        {stock && <TextField label={t(type === "blood" ? "resources.addDialog.units" : "resources.addDialog.doses")} inputMode="numeric" value={qty} onChange={setQty} errorMessage={fields?.quantity} isInvalid={!!fields?.quantity} />}
        {create.isError && !fields && <p role="alert" className="text-meta text-alert">{create.error.message}</p>}
      </div>
    </Dialog>
  );
}

function StockDialog({ resource, onClose }: { resource: Resource; onClose: () => void }) {
  const t = useT();
  const update = useUpdateResource();
  const [qty, setQty] = useState(String(resource.quantity ?? ""));
  const n = Number(qty);
  return (
    <Dialog
      isOpen
      onOpenChange={(o) => !o && onClose()}
      size="sm"
      title={t("resources.stock.title")}
      description={t("resources.stock.description", { name: resource.name, threshold: resource.threshold ?? "—" })}
      footer={(close) => (
        <>
          <Button variant="ghost" onPress={close}>{t("resources.cancel")}</Button>
          <Button
            variant="primary"
            isDisabled={qty === "" || !Number.isInteger(n) || n < 0 || update.isPending}
            onPress={() => update.mutate({ id: resource.id, version: resource.version, patch: { quantity: n } }, { onSuccess: close })}
          >
            {t("resources.save")}
          </Button>
        </>
      )}
    >
      <TextField
        label={t("resources.stock.quantity")}
        inputMode="numeric"
        value={qty}
        onChange={setQty}
        autoFocus
        description={resource.threshold && n < resource.threshold ? t("resources.stock.below") : undefined}
      />
    </Dialog>
  );
}

function LendDialog({ resource, onClose }: { resource: Resource; onClose: () => void }) {
  const t = useT();
  const lend = useLendResource();
  const { data: hospitals = [], isLoading } = useLendTargets();
  const stock = resource.type === "blood" || resource.type === "pharmacy";
  const week = new Date(Date.now() + 7 * 86_400_000).toISOString().slice(0, 10);
  const [hospitalId, setHospitalId] = useState<string | null>(null);
  const [qty, setQty] = useState("1");
  const [due, setDue] = useState(week);
  const n = Number(qty);
  const okQty = Number.isInteger(n) && n >= 1 && (!stock || n <= (resource.quantity ?? 0));
  return (
    <Dialog
      isOpen
      onOpenChange={(o) => !o && onClose()}
      size="sm"
      title={t("resources.lend.title")}
      description={t("resources.lend.description", { name: resource.name })}
      footer={(close) => (
        <>
          <Button variant="ghost" onPress={close}>{t("resources.cancel")}</Button>
          <Button
            variant="primary"
            isDisabled={!hospitalId || !okQty || !due || lend.isPending}
            onPress={() => lend.mutate({ id: resource.id, hospitalId: hospitalId!, quantity: stock ? n : 1, dueAt: new Date(`${due}T18:00:00`).toISOString() }, { onSuccess: close })}
          >
            {t("resources.lend.submit")}
          </Button>
        </>
      )}
    >
      <div className="flex flex-col gap-4">
        <Select
          label={t("resources.lend.hospital")}
          placeholder={isLoading ? "…" : undefined}
          selectedKey={hospitalId}
          onSelectionChange={(k) => setHospitalId(String(k))}
          options={hospitals.map((h) => ({ id: h.id, label: `${h.name} · ${h.node}` }))}
        />
        {stock && <TextField label={t("resources.lend.quantity")} inputMode="numeric" value={qty} onChange={setQty} description={`${resource.quantity ?? 0} ${t("resources.lend.inStock")}`} />}
        <label className="flex flex-col gap-1.5">
          <span className="text-body-strong">{t("resources.lend.due")}</span>
          <input type="date" className={fieldClass} value={due} min={new Date().toISOString().slice(0, 10)} onChange={(e) => setDue(e.target.value)} />
        </label>
      </div>
    </Dialog>
  );
}
