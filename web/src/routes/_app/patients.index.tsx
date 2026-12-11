import { useMemo, useState } from "react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";
import { CloudCheckIcon, ExportIcon, FileArrowUpIcon, FunnelIcon, PlusIcon } from "@phosphor-icons/react";
import { PageHeader, PageTitle } from "@/components/shell/page-header";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { SearchField, Select } from "@/components/ui/fields";
import { Tabs } from "@/components/ui/tabs";
import { Pagination } from "@/components/ui/pagination";
import { Skeleton } from "@/components/ui/feedback";
import { PatientsTable } from "@/components/patients/patients-table";
import { ColumnsMenu } from "@/components/patients/columns-menu";
import { NewPatientDialog } from "@/components/patients/new-patient";
import { ImportDialog } from "@/components/patients/import-dialog";
import { useColumns, usePatients, useStaff } from "@/hooks/queries";
import { useDepartment } from "@/stores/ui";
import { deptName } from "@/lib/departments";
import { STATUS } from "@/lib/patients";
import { downloadCsv } from "@/lib/csv";
import { ageOf, fullName, listPatients, type PatientQuery, type PatientTab } from "@/api/patients";

export const Route = createFileRoute("/_app/patients/")({
  validateSearch: (s: Record<string, unknown>): { new?: number } => (s.new ? { new: 1 } : {}),
  component: PatientsPage,
});

const PAGE_SIZE = 10;
const TABS: PatientTab[] = ["all", "admitted", "critical", "observation", "outpatient", "discharged"];

function PatientsPage() {
  const { dept } = useDepartment();
  const navigate = useNavigate({ from: "/patients/" });
  const search = Route.useSearch();
  const [q, setQ] = useState("");
  const [tab, setTab] = useState<PatientTab>("all");
  const [ward, setWard] = useState<string>("");
  const [attending, setAttending] = useState<string>("");
  const [page, setPage] = useState(1);
  const [sort, setSort] = useState<PatientQuery["sort"]>();
  const [dir, setDir] = useState<"asc" | "desc">("asc");
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [importing, setImporting] = useState(false);

  const query: PatientQuery = { dept, tab, q, ward: ward || undefined, attending: attending || undefined, page, pageSize: PAGE_SIZE, sort, dir };
  const patients = usePatients(query);
  const columns = useColumns(dept);
  const { data: staff = [] } = useStaff();
  const data = patients.data;
  const reset = () => {
    setPage(1);
    setSelected(new Set());
  };

  const tabItems = useMemo(() => TABS.map((t) => ({ id: t, label: t === "all" ? "All" : STATUS[t].label, count: data?.counts[t] ?? "·" })), [data?.counts]);

  const exportCsv = async () => {
    const all = await listPatients({ ...query, page: 1, pageSize: 10_000 });
    const cols = (columns.data ?? []).filter((c) => !c.builtIn);
    downloadCsv(`saga-${dept}-patients.csv`, [
      ["MRN", "Name", "Age", "Sex", "Blood", "Ward", "Bed", "Attending", "Status", "Allergies", ...cols.map((c) => c.label)],
      ...all.rows.map((p) => [
        p.mrn, fullName(p), ageOf(p.dob), p.sex, p.bloodType, p.ward, p.bed, staff.find((s) => s.id === p.attendingId)?.name, STATUS[p.status].label, p.allergies.join("; "),
        ...cols.map((c) => (p.custom[c.id] == null ? "" : String(p.custom[c.id]))),
      ]),
    ]);
    toast.success(`Exported ${all.total} patients`, { description: `saga-${dept}-patients.csv` });
  };

  return (
    <>
      <PageHeader title={<PageTitle k="nav.patients" />} />
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2 text-body text-muted-foreground">
            {data ? <span>{data.counts.all} patients in {deptName(dept)}</span> : <Skeleton className="h-4 w-40" />}
            <span className="text-faint-foreground">·</span>
            <CloudCheckIcon size={16} className="text-primary" />
            <span>Synced with 6 hospitals · 2 min ago</span>
          </div>
          <div className="flex items-center gap-2">
            <Button icon={FileArrowUpIcon} onPress={() => setImporting(true)}>Import</Button>
            <Button icon={ExportIcon} onPress={exportCsv} isDisabled={!data}>Export</Button>
            <Button variant="primary" icon={PlusIcon} onPress={() => navigate({ search: { new: 1 } })}>New patient</Button>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <SearchField placeholder="Search name, MRN, CNAS number…" value={q} onChange={(v) => { setQ(v); reset(); }} className="w-full sm:w-[360px]" />
          <Select
            aria-label="Ward"
            className="w-44"
            selectedKey={ward || "__all"}
            onSelectionChange={(k) => { setWard(k === "__all" ? "" : String(k)); reset(); }}
            options={[{ id: "__all", label: "All wards" }, ...(data?.wards ?? []).map((w) => ({ id: w, label: w }))]}
          />
          <Select
            aria-label="Attending"
            className="w-48"
            selectedKey={attending || "__all"}
            onSelectionChange={(k) => { setAttending(k === "__all" ? "" : String(k)); reset(); }}
            options={[{ id: "__all", label: "Any attending" }, ...(data?.attendings ?? []).map((a) => ({ id: a.id, label: a.name }))]}
          />
          <div className="flex-1" />
          {(q || ward || attending || tab !== "all") && (
            <Button variant="ghost" icon={FunnelIcon} onPress={() => { setQ(""); setWard(""); setAttending(""); setTab("all"); reset(); }}>
              Clear filters
            </Button>
          )}
          <ColumnsMenu />
        </div>

        <Card className="overflow-hidden">
          <div className="border-b border-separator px-4 pt-2">
            <Tabs aria-label="Patient status" items={tabItems} selectedKey={tab} onSelectionChange={(t) => { setTab(t as PatientTab); reset(); }} />
          </div>
          <PatientsTable
            rows={data?.rows}
            columns={columns.data ?? []}
            staff={staff}
            isLoading={patients.isLoading || columns.isLoading}
            isError={patients.isError}
            onRetry={() => patients.refetch()}
            selected={selected}
            onSelect={setSelected}
            sort={sort}
            dir={dir}
            onSort={(s) => {
              if (s === sort) setDir(dir === "asc" ? "desc" : "asc");
              else {
                setSort(s);
                setDir("asc");
              }
            }}
            pageSize={PAGE_SIZE}
          />
          <div className="flex items-center justify-between border-t border-separator px-4 py-3">
            <span className="text-meta text-faint-foreground">
              {data ? `Showing ${data.total ? (page - 1) * PAGE_SIZE + 1 : 0}–${Math.min(page * PAGE_SIZE, data.total)} of ${data.total}` : "Loading…"}
              {selected.size > 0 && ` · ${selected.size} selected`}
              {patients.isFetching && !patients.isLoading && " · updating…"}
            </span>
            <Pagination page={page} pageCount={Math.ceil((data?.total ?? 0) / PAGE_SIZE)} onChange={setPage} />
          </div>
        </Card>
      </div>
      <ImportDialog isOpen={importing} onOpenChange={setImporting} />
      <NewPatientDialog isOpen={!!search.new} onOpenChange={(o) => !o && navigate({ search: {} })} />
    </>
  );
}
