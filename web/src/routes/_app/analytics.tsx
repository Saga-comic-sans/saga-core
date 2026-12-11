import { useState } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { toast } from "sonner";
import { ArrowsLeftRightIcon, BedIcon, ClockIcon, DownloadSimpleIcon, UserPlusIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { PageHeader, PageTitle } from "@/components/shell/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Chip } from "@/components/ui/badges";
import { SegmentedControl } from "@/components/ui/tabs";
import { ErrorState, Skeleton, SkeletonLines } from "@/components/ui/feedback";
import { StatCard } from "@/components/ui/stat-card";
import { BarList, Histogram, LevelBars, MonthlyBars, Swatch } from "@/components/charts/charts";
import { useAnalytics } from "@/hooks/queries";
import { useDepartment } from "@/stores/ui";
import { deptName } from "@/lib/departments";
import { num } from "@/lib/format";
import { downloadCsv } from "@/shared/lib/download";

export const Route = createFileRoute("/_app/analytics")({ component: AnalyticsPage });

const FLOW_RAMP = ["bg-heat-1", "bg-heat-2", "bg-heat-3", "bg-heat-4", "bg-primary"];

function AnalyticsPage() {
  const { dept } = useDepartment();
  const { data: a, isLoading, isError, refetch } = useAnalytics(dept);
  const [period, setPeriod] = useState("month");

  const exportReport = () => {
    if (!a) return;
    downloadCsv(`saga-${dept}-analytics-2026.csv`, [["Month", "Admissions 2026", "Admissions 2025"], ...a.monthly.map((m) => [m.month, m.thisYear, m.lastYear])]);
    toast.success("Report exported", { description: `saga-${dept}-analytics-2026.csv` });
  };

  if (isError) return (<><PageHeader title={<PageTitle k="nav.analytics" />} /><ErrorState onRetry={() => refetch()} /></>);

  const k = a?.kpis;
  const flowTotal = a?.flow.reduce((s, f) => s + f.count, 0) ?? 0;
  const ward = a?.wards.find((w) => w.used / w.total >= 0.9);

  return (
    <>
      <PageHeader title={<PageTitle k="nav.analytics" />} />
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <span className="text-body text-muted-foreground">{deptName(dept)} at CHU Alger · January – December 2026</span>
          <div className="flex flex-wrap items-center gap-2">
            <SegmentedControl aria-label="Period" value={period} onChange={setPeriod} items={[{ id: "week", label: "Weekly" }, { id: "month", label: "Monthly" }, { id: "year", label: "Yearly" }]} />
            <Button icon={DownloadSimpleIcon} onPress={exportReport} isDisabled={!a}>Export report</Button>
          </div>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 md:gap-4 xl:grid-cols-4">
          <StatCard icon={UserPlusIcon} label="Admissions" loading={isLoading} value={k && num(k.admissions)} chip={k && <Chip tone="green">+{k.admissionsDelta}% vs 2025</Chip>} />
          <StatCard icon={BedIcon} label="Bed occupancy" loading={isLoading} value={k && `${k.occupancy}%`} chip={k && <Chip tone="neutral">+{k.occupancyDelta} pts</Chip>} />
          <StatCard icon={ClockIcon} label="Average stay" loading={isLoading} value={k && `${k.avgStay} days`} chip={k && <Chip tone="green">{k.avgStayDelta} days</Chip>} />
          <StatCard icon={ArrowsLeftRightIcon} label="Inter-hospital requests" loading={isLoading} value={k?.requests} chip={k && <Chip tone="neutral">{k.requestsIncoming} incoming</Chip>} />
        </div>

        <div className="grid grid-cols-1 gap-4 xl:grid-cols-[1fr_520px]">
          <Card className="flex flex-col gap-4 p-6">
            <CardHeader title="Admissions" description="Per month · 2026 against 2025" />
            <div className="flex items-center gap-4 text-meta text-muted-foreground">
              <span className="flex items-center gap-1.5"><Swatch className="bg-foreground" /> 2026</span>
              <span className="flex items-center gap-1.5"><Swatch className="bg-input" /> 2025</span>
              <span className="flex items-center gap-1.5"><Swatch className="bg-primary" /> Current month</span>
            </div>
            {a ? <MonthlyBars data={a.monthly} highlight={11} /> : <Skeleton className="h-[220px] w-full rounded-[12px]" />}
          </Card>
          <Card className="flex flex-col gap-5 p-6">
            <CardHeader title="Bed occupancy by ward" description="Today 08:00 · beds in use / total" />
            {a ? <LevelBars rows={a.wards.map((w) => ({ label: w.ward, used: w.used, total: w.total }))} /> : <SkeletonLines lines={5} />}
            {ward && (
              <p className="mt-auto flex items-center gap-2 text-meta text-muted-foreground">
                <WarningCircleIcon size={16} weight="bold" className="text-alert" /> {ward.ward} is full · 2 transfer requests sent to EPH Blida and CHU Oran
              </p>
            )}
          </Card>
        </div>

        <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
          <Card className="flex flex-col gap-4 p-6">
            <CardHeader title="Patient flow today" description="Emergency to discharge · live" action={a && <Chip tone="neutral">{flowTotal} patients</Chip>} />
            {a ? (
              <>
                <div className="flex h-7 gap-0.5" role="img" aria-label="Patient flow by stage">
                  {a.flow.map((f, i) => <span key={f.stage} title={`${f.stage}: ${f.count}`} className={`${FLOW_RAMP[i]} rounded-[4px] transition-[flex-grow] duration-700`} style={{ flexGrow: f.count }} />)}
                </div>
                <ul className="flex flex-col divide-y divide-separator">
                  {a.flow.map((f, i) => (
                    <li key={f.stage} className="flex items-center gap-2.5 py-2">
                      <Swatch className={FLOW_RAMP[i]} />
                      <span className="flex-1 text-body">{f.stage}</span>
                      {f.wait && <span className="text-meta text-faint-foreground">median {f.wait}</span>}
                      <span className="w-7 text-right text-body-strong tabular-nums">{f.count}</span>
                    </li>
                  ))}
                </ul>
              </>
            ) : <SkeletonLines lines={6} />}
          </Card>
          <Card className="flex flex-col gap-4 p-6">
            <CardHeader title="Length of stay" description={`Days in hospital · ${a ? num(a.kpis.admissions) : "…"} stays 2026`} action={<Chip tone="neutral">median 4 d</Chip>} />
            {a ? <Histogram data={a.stay} highlight={3} label="Length of stay distribution" /> : <Skeleton className="h-[200px] w-full rounded-[12px]" />}
          </Card>
          <Card className="flex flex-col gap-4 p-6">
            <CardHeader title="Top diagnoses" description="ICD-10 · admissions this year" />
            {a ? (
              <BarList rows={a.diagnoses.map((d) => ({ key: d.code, value: d.count, label: <><span className="w-12 text-mono text-faint-foreground">{d.code}</span>{d.label}</> }))} />
            ) : <SkeletonLines lines={5} />}
          </Card>
        </div>
      </div>
    </>
  );
}
