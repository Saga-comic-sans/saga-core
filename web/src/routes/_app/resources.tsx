import { useMemo, useState } from "react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { BedIcon, DropIcon, HeartbeatIcon, PlusIcon, ShareNetworkIcon, StackIcon } from "@phosphor-icons/react";
import { PageHeader, PageTitle } from "@/components/shell/page-header";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Chip } from "@/components/ui/badges";
import { SearchField, Select, TextField } from "@/components/ui/fields";
import { Tabs, SegmentedControl } from "@/components/ui/tabs";
import { Dialog } from "@/components/ui/overlays";
import { ErrorState, Skeleton } from "@/components/ui/feedback";
import { StatCard } from "@/components/ui/stat-card";
import { ResourceGrid } from "@/components/resources/resource-grid";
import { useCreateResource, useResources, useUpdateResource } from "@/hooks/queries";
import { useDepartment } from "@/stores/ui";
import { deptName } from "@/lib/departments";
import { RESOURCE_STATUS, RESOURCE_TYPES } from "@/lib/resources";
import type { Resource, ResourceType } from "@/mocks/types";

export const Route = createFileRoute("/_app/resources")({ component: ResourcesPage });

function ResourcesPage() {
  const { dept } = useDepartment();
  const navigate = useNavigate();
  const { data, isLoading, isError, refetch } = useResources(dept);
  const [tab, setTab] = useState<string>("all");
  const [q, setQ] = useState("");
  const [status, setStatus] = useState("all");
  const [adding, setAdding] = useState(false);
  const [stock, setStock] = useState<Resource | null>(null);

  const filtered = useMemo(
    () =>
      data?.items.filter(
        (r) => (tab === "all" || r.type === tab) && (status === "all" || r.status === status) && (!q || `${r.name} ${r.code} ${r.location}`.toLowerCase().includes(q.toLowerCase())),
      ),
    [data, tab, status, q],
  );
  const k = data?.kpis;
  const counts = (t: string) => (t === "all" ? data?.items.length : data?.items.filter((r) => r.type === t).length) ?? "·";

  return (
    <>
      <PageHeader title={<PageTitle k="nav.resources" />} />
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2 text-body text-muted-foreground">
            {data ? <span>{data.items.length} resources in {deptName(dept)}</span> : <Skeleton className="h-4 w-44" />}
            <span className="text-faint-foreground">·</span>
            <ShareNetworkIcon size={16} />
            <span>{k ? `${k.shared} offered to the network · ${k.onLoan} on loan to CHU Oran` : "…"}</span>
          </div>
          <div className="flex items-center gap-2">
            <Button icon={ShareNetworkIcon} onPress={() => navigate({ to: "/workflows", search: { run: "wf-014" } })}>Request from network</Button>
            <Button variant="primary" icon={PlusIcon} onPress={() => setAdding(true)}>Add resource</Button>
          </div>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 md:gap-4 xl:grid-cols-4">
          <StatCard icon={BedIcon} label="Beds available" loading={!k} value={k && `${k.bedsFree} / ${k.bedsTotal}`} chip={k && <Chip tone="neutral">{Math.round((1 - k.bedsFree / k.bedsTotal) * 100)}% occupied</Chip>} />
          <StatCard icon={HeartbeatIcon} label="Ventilators free" loading={!k} value={k && `${k.ventilatorsFree} / ${k.ventilatorsTotal}`} chip={k && k.ventilatorsFree < 3 ? <Chip tone="alert">Low</Chip> : <Chip tone="neutral">OK</Chip>} />
          <StatCard icon={DropIcon} label="O− blood units" loading={!k} value={k?.oNeg} chip={k && (k.oNeg < k.oNegThreshold ? <Chip tone="alert">Below safety stock</Chip> : <Chip tone="green">Above threshold</Chip>)} />
          <StatCard icon={ShareNetworkIcon} label="Shared with network" loading={!k} value={k?.shared} chip={k && <Chip tone="green">{k.onLoan} on loan</Chip>} />
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <SearchField placeholder="Search beds, equipment, stock…" value={q} onChange={setQ} className="w-full sm:w-[360px]" />
          <Select aria-label="Status" className="w-44" selectedKey={status} onSelectionChange={(s) => setStatus(String(s))} options={[{ id: "all", label: "Any status" }, ...Object.entries(RESOURCE_STATUS).map(([id, s]) => ({ id, label: s.label }))]} />
          <div className="flex-1" />
          <span className="flex items-center gap-1.5 text-meta text-faint-foreground"><StackIcon size={14} /> Grouped by type</span>
        </div>

        <Card className="overflow-hidden">
          <div className="border-b border-separator px-4 pt-2">
            <Tabs aria-label="Resource type" items={RESOURCE_TYPES.map((t) => ({ id: t.id, label: t.label, count: counts(t.id) }))} selectedKey={tab} onSelectionChange={setTab} />
          </div>
          {isError ? <ErrorState onRetry={() => refetch()} /> : <ResourceGrid items={filtered} loading={isLoading} dept={dept} onEditStock={setStock} />}
        </Card>
      </div>
      <AddResourceDialog isOpen={adding} onOpenChange={setAdding} />
      {stock && <StockDialog resource={stock} onClose={() => setStock(null)} />}
    </>
  );
}

function AddResourceDialog({ isOpen, onOpenChange }: { isOpen: boolean; onOpenChange: (o: boolean) => void }) {
  const { dept } = useDepartment();
  const create = useCreateResource(dept);
  const [type, setType] = useState<ResourceType>("equipment");
  const [name, setName] = useState("");
  const [location, setLocation] = useState("");
  const [qty, setQty] = useState("");
  const stock = type === "blood" || type === "pharmacy";
  return (
    <Dialog
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      title="Add resource"
      description={`Registered on node-03 for ${deptName(dept)}. You can offer it to the network afterwards.`}
      footer={(close) => (
        <>
          <Button variant="ghost" onPress={close}>Cancel</Button>
          <Button variant="primary" isDisabled={!name.trim() || !location.trim() || create.isPending} onPress={() => create.mutate({ name, type, location, quantity: stock ? Number(qty) || 0 : undefined, departmentId: dept }, { onSuccess: () => { setName(""); setLocation(""); setQty(""); close(); } })}>
            {create.isPending ? "Adding…" : "Add resource"}
          </Button>
        </>
      )}
    >
      <div className="flex flex-col gap-4">
        <SegmentedControl aria-label="Type" value={type} onChange={(v) => setType(v as ResourceType)} items={[{ id: "bed", label: "Bed" }, { id: "equipment", label: "Equipment" }, { id: "blood", label: "Blood" }, { id: "pharmacy", label: "Medicine" }]} className="w-full" />
        <TextField label="Name" placeholder={type === "bed" ? "Bed 19" : type === "blood" ? "B− packed red cells" : type === "pharmacy" ? "Heparin 5000 IU" : "Syringe pump · Alaris"} value={name} onChange={setName} autoFocus />
        <TextField label="Location" placeholder="Cardio B · bay 4" value={location} onChange={setLocation} />
        {stock && <TextField label={type === "blood" ? "Units in stock" : "Doses in stock"} inputMode="numeric" value={qty} onChange={setQty} />}
      </div>
    </Dialog>
  );
}

function StockDialog({ resource, onClose }: { resource: Resource; onClose: () => void }) {
  const { dept } = useDepartment();
  const update = useUpdateResource(dept);
  const [qty, setQty] = useState(String(resource.quantity ?? ""));
  const n = Number(qty);
  return (
    <Dialog
      isOpen
      onOpenChange={(o) => !o && onClose()}
      size="sm"
      title="Update stock"
      description={`${resource.name} · safety stock ${resource.threshold ?? "—"}`}
      footer={(close) => (
        <>
          <Button variant="ghost" onPress={close}>Cancel</Button>
          <Button variant="primary" isDisabled={qty === "" || Number.isNaN(n) || update.isPending} onPress={() => update.mutate({ id: resource.id, patch: { quantity: n } }, { onSuccess: close })}>Save</Button>
        </>
      )}
    >
      <TextField label="Quantity" inputMode="numeric" value={qty} onChange={setQty} autoFocus description={resource.threshold && n < resource.threshold ? "Below the safety stock: a blood transfer request will be suggested." : undefined} />
    </Dialog>
  );
}
