import { useState } from "react";
import { getRouteApi } from "@tanstack/react-router";
import { CloudCheckIcon, ExportIcon, FileArrowUpIcon, FunnelIcon, PlusIcon, ProhibitIcon } from "@phosphor-icons/react";
import { PageHeader, PageTitle } from "@/components/shell/page-header";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { SearchField, Select } from "@/components/ui/fields";
import { Tabs } from "@/components/ui/tabs";
import { Pagination } from "@/components/ui/pagination";
import { Skeleton } from "@/components/ui/feedback";
import { useDepartment } from "@/stores/ui";
import { deptName } from "@/lib/departments";
import { useDepartmentNames } from "@/shared/stores/departments-store";
import { useT } from "@/i18n";
import { useColumns, usePatients, useStaff } from "../api/queries";
import { useExportPatients } from "../api/mutations";
import { PAGE_SIZE, STATUS, toPatientQuery } from "../lib/patients";
import { PATIENT_TABS, type PatientSort, type PatientsSearch } from "../types";
import { PatientsTable } from "./patients-table";
import { ColumnsMenu } from "./columns-menu";
import { NewPatientDialog } from "./new-patient-dialog";
import { ImportDialog } from "./import-dialog";
import { useCan } from "@/shared/lib/use-can";

const route = getRouteApi("/_app/patients/");

export function PatientsPage() {
  const t = useT();
  const { dept } = useDepartment();
  const closedReason = useDepartmentNames((s) => s.closed[dept]);
  const can = useCan();
  const closedWhy = closedReason === undefined ? undefined : t("patients.list.closedHint");
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const { tab = "all", q = "", ward, attending, page = 1, sort, dir = "asc" } = search;
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [importing, setImporting] = useState(false);

  const query = toPatientQuery(dept, search);
  const patients = usePatients(query);
  const columns = useColumns(dept);
  const { data: staff = [] } = useStaff();
  const exportCsv = useExportPatients();
  const data = patients.data;

  const setFilters = (patch: Partial<PatientsSearch>) => {
    setSelected(new Set());
    navigate({ search: (prev) => ({ ...prev, ...patch, page: undefined }), replace: true });
  };
  const clearFilters = () => setFilters({ tab: undefined, q: undefined, ward: undefined, attending: undefined });
  const hasFilters = !!(q || ward || attending || tab !== "all");
  const handleSort = (s: PatientSort) => setFilters(s === sort ? { dir: dir === "asc" ? "desc" : undefined } : { sort: s, dir: undefined });

  const tabItems = PATIENT_TABS.map((id) => ({ id, label: id === "all" ? "All" : STATUS[id].label, count: data?.counts[id] ?? "·" }));

  return (
    <>
      <PageHeader title={<PageTitle k="nav.patients" />} />
      <div className="flex flex-col gap-4">
        {closedReason !== undefined && (
          <div role="status" className="flex items-start gap-2 rounded-card bg-subtle px-4 py-3 text-body">
            <ProhibitIcon size={18} className="mt-0.5 shrink-0" />
            <span>
              <span className="text-body-strong">{t("patients.list.closed", { dept: deptName(dept) })}</span> {closedReason}{" "}
              <span className="text-muted-foreground">{t("patients.list.closedHint")}</span>
            </span>
          </div>
        )}
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2 text-body text-muted-foreground">
            {data ? <span>{t("patients.list.inDept", { n: data.counts.all ?? data.total, dept: deptName(dept) })}</span> : <Skeleton className="h-4 w-40" />}
            <span className="text-faint-foreground">·</span>
            <CloudCheckIcon size={16} className="text-primary" />
            <span>{t("patients.list.savedHere")}</span>
          </div>
          <div className="flex items-center gap-2">
            {can("create", "patient", dept) && <span title={closedWhy}><Button icon={FileArrowUpIcon} isDisabled={!!closedWhy} onPress={() => setImporting(true)}>Import</Button></span>}
            <Button icon={ExportIcon} onPress={() => exportCsv.mutate(query)} isDisabled={!data || exportCsv.isPending}>{exportCsv.isPending ? t("patients.list.exporting") : "Export"}</Button>
            {can("create", "patient", dept) && <span title={closedWhy}><Button variant="primary" icon={PlusIcon} isDisabled={!!closedWhy} onPress={() => navigate({ search: (prev) => ({ ...prev, new: 1 }) })}>New patient</Button></span>}
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <SearchField placeholder="Search name, MRN, CNAS number…" value={q} onChange={(v) => setFilters({ q: v || undefined })} className="w-full sm:w-[360px]" />
          <Select
            aria-label="Ward"
            className="w-44"
            selectedKey={ward ?? "__all"}
            onSelectionChange={(k) => setFilters({ ward: k === "__all" ? undefined : String(k) })}
            options={[{ id: "__all", label: "All wards" }, ...(data?.wards ?? []).map((w) => ({ id: w, label: w }))]}
          />
          <Select
            aria-label="Attending"
            className="w-48"
            selectedKey={attending ?? "__all"}
            onSelectionChange={(k) => setFilters({ attending: k === "__all" ? undefined : String(k) })}
            options={[{ id: "__all", label: "Any attending" }, ...(data?.attendings ?? []).map((a) => ({ id: a.id, label: a.name }))]}
          />
          <div className="flex-1" />
          {hasFilters ? <Button variant="ghost" icon={FunnelIcon} onPress={clearFilters}>Clear filters</Button> : null}
          <ColumnsMenu />
        </div>

        <Card className="overflow-hidden">
          <div className="border-b border-separator px-4 pt-2">
            <Tabs aria-label="Patient status" items={tabItems} selectedKey={tab} onSelectionChange={(k) => setFilters({ tab: k === "all" ? undefined : (k as PatientsSearch["tab"]) })} />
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
            onSort={handleSort}
            pageSize={PAGE_SIZE}
            emptyAction={hasFilters ? <Button onPress={clearFilters}>Clear filters</Button> : undefined}
          />
          <div className="flex items-center justify-between border-t border-separator px-4 py-3">
            <span className="text-meta text-faint-foreground">
              {data ? `Showing ${data.total ? (page - 1) * PAGE_SIZE + 1 : 0}–${Math.min(page * PAGE_SIZE, data.total)} of ${data.total}` : "Loading…"}
              {selected.size > 0 && ` · ${selected.size} selected`}
              {patients.isFetching && !patients.isLoading && " · updating…"}
            </span>
            <Pagination page={page} pageCount={data?.pageCount ?? 1} onChange={(p) => navigate({ search: (prev) => ({ ...prev, page: p > 1 ? p : undefined }) })} />
          </div>
        </Card>
      </div>
      <ImportDialog isOpen={importing} onOpenChange={setImporting} />
      <NewPatientDialog isOpen={!!search.new} onOpenChange={(o) => !o && navigate({ search: (prev) => ({ ...prev, new: undefined }) })} />
    </>
  );
}
