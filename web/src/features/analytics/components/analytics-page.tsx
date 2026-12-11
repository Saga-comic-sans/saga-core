import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { ArrowsLeftRightIcon, BedIcon, ClockIcon, DownloadSimpleIcon, UserPlusIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { PageHeader, PageTitle } from "@/components/shell/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Chip } from "@/components/ui/badges";
import { SegmentedControl } from "@/components/ui/tabs";
import { ErrorState, Skeleton, SkeletonLines } from "@/components/ui/feedback";
import { StatCard } from "@/components/ui/stat-card";
import { useT } from "@/i18n";
import { deptName } from "@/lib/departments";
import { num } from "@/lib/format";
import { useDepartment } from "@/stores/ui";
import { useExportAnalytics } from "../api/mutations";
import { useAnalytics } from "../api/queries";
import { periodOf } from "../lib/search";
import { ANALYTICS_PERIODS, type AnalyticsPeriod } from "../types";
import { BarList, Histogram, LevelBars, MonthlyBars, Swatch } from "./charts";

const route = getRouteApi("/_app/analytics");

const FLOW_RAMP = ["bg-heat-1", "bg-heat-2", "bg-heat-3", "bg-heat-4", "bg-primary"];
const signed = (n: number) => (n > 0 ? `+${n}` : String(n));

/** The department's analytics. The period lives in the URL (?period=year). */
export function AnalyticsPage() {
  const t = useT();
  const { dept } = useDepartment();
  const navigate = useNavigate();
  const period = periodOf(route.useSearch());
  const { data: a, isLoading, isError, refetch } = useAnalytics(dept, period);
  const exportReport = useExportAnalytics(t("analytics.exported"), t("analytics.exportError"));
  const year = new Date().getFullYear();

  if (isError) return (<><PageHeader title={<PageTitle k="nav.analytics" />} /><ErrorState title={t("analytics.errorTitle")} onRetry={() => refetch()} /></>);

  const k = a?.kpis;
  const periodItems = ANALYTICS_PERIODS.map((id) => ({ id, label: t(id === "week" ? "analytics.weekly" : id === "month" ? "analytics.monthly" : "analytics.yearly") }));

  return (
    <>
      <PageHeader title={<PageTitle k="nav.analytics" />} />
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <span className="text-body text-muted-foreground">{t("analytics.subtitle", { dept: deptName(dept), period: t(`analytics.period.${period}`) })}</span>
          <div className="flex flex-wrap items-center gap-2">
            <SegmentedControl
              aria-label={t("analytics.periodLabel")}
              value={period}
              onChange={(id) => navigate({ to: "/analytics", search: id === "month" ? {} : { period: id as AnalyticsPeriod } })}
              items={periodItems}
            />
            <Button icon={DownloadSimpleIcon} onPress={() => exportReport.mutate({ dept, period })} isDisabled={!a || exportReport.isPending}>
              {exportReport.isPending ? t("analytics.exporting") : t("analytics.export")}
            </Button>
          </div>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 md:gap-4 xl:grid-cols-4">
          <StatCard icon={UserPlusIcon} label={t("analytics.admissions")} loading={isLoading} value={k && num(k.admissions)} chip={k && <Chip tone="neutral">{t("analytics.vsPrevious", { n: signed(k.admissionsDelta) })}</Chip>} />
          <StatCard icon={BedIcon} label={t("analytics.occupancy")} loading={isLoading} value={k && `${k.occupancy}%`} />
          <StatCard icon={ClockIcon} label={t("analytics.avgStay")} loading={isLoading} value={k && t("analytics.days", { n: k.avgStay })} chip={k && k.avgStayDelta !== 0 && <Chip tone="neutral">{t("analytics.days", { n: signed(k.avgStayDelta) })}</Chip>} />
          <StatCard icon={ArrowsLeftRightIcon} label={t("analytics.requests")} loading={isLoading} value={k?.requests} chip={k && <Chip tone="neutral">{t("analytics.incoming", { n: k.requestsIncoming })}</Chip>} />
        </div>

        <div className="grid grid-cols-1 gap-4 xl:grid-cols-[1fr_520px]">
          <Card className="flex flex-col gap-4 p-6">
            <CardHeader title={t("analytics.admissionsChart")} description={t("analytics.admissionsChartDesc", { year, last: year - 1 })} />
            <div className="flex items-center gap-4 text-meta text-muted-foreground">
              <span className="flex items-center gap-1.5"><Swatch className="bg-foreground" /> {year}</span>
              <span className="flex items-center gap-1.5"><Swatch className="bg-input" /> {year - 1}</span>
              <span className="flex items-center gap-1.5"><Swatch className="bg-primary" /> {t("analytics.currentMonth")}</span>
            </div>
            {a ? <MonthlyBars data={a.monthly} highlight={new Date().getMonth()} year={year} /> : <Skeleton className="h-[220px] w-full rounded-[12px]" />}
          </Card>
          <Card className="flex flex-col gap-5 p-6">
            <CardHeader title={t("analytics.wards")} description={t("analytics.wardsDesc")} />
            {!a ? <SkeletonLines lines={5} /> : a.wards.length === 0 ? <p className="text-meta text-muted-foreground">{t("analytics.wardsEmpty")}</p> : <LevelBars rows={a.wards.map((w) => ({ label: w.ward, used: w.used, total: w.total }))} />}
            {a?.fullWard && (
              <p className="mt-auto flex items-center gap-2 text-meta text-muted-foreground">
                <WarningCircleIcon size={16} weight="bold" className="text-alert" /> {t("analytics.wardFull", a.fullWard)}
              </p>
            )}
          </Card>
        </div>

        <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
          <Card className="flex flex-col gap-4 p-6">
            <CardHeader title={t("analytics.flow")} description={t("analytics.flowDesc")} action={a && <Chip tone="neutral">{t("analytics.patients", { n: a.flowTotal })}</Chip>} />
            {a ? (
              <>
                <div className="flex h-7 gap-0.5" role="img" aria-label={t("analytics.flowAria")}>
                  {a.flow.map((f, i) => <span key={f.stage} title={`${f.stage}: ${f.count}`} className={`${FLOW_RAMP[i]} rounded-[4px] transition-[flex-grow] duration-700`} style={{ flexGrow: f.count }} />)}
                </div>
                <ul className="flex flex-col divide-y divide-separator">
                  {a.flow.map((f, i) => (
                    <li key={f.stage} className="flex items-center gap-2.5 py-2">
                      <Swatch className={FLOW_RAMP[i]} />
                      <span className="flex-1 text-body">{f.stage}</span>
                      <span className="w-7 text-right text-body-strong tabular-nums">{f.count}</span>
                    </li>
                  ))}
                </ul>
              </>
            ) : <SkeletonLines lines={6} />}
          </Card>
          <Card className="flex flex-col gap-4 p-6">
            <CardHeader title={t("analytics.stay")} description={t("analytics.stayDesc", { n: a ? num(a.kpis.admissions) : "…" })} action={k && <Chip tone="neutral">{t("analytics.stayMean", { n: k.avgStay })}</Chip>} />
            {a ? <Histogram data={a.stay} highlight={a.stayPeak} label={t("analytics.stayAria")} stayLabel={t("analytics.stays")} /> : <Skeleton className="h-[200px] w-full rounded-[12px]" />}
          </Card>
          <Card className="flex flex-col gap-4 p-6">
            <CardHeader title={t("analytics.diagnoses")} description={t("analytics.diagnosesDesc")} />
            {!a ? <SkeletonLines lines={5} /> : a.diagnoses.length === 0 ? <p className="text-meta text-muted-foreground">{t("analytics.diagnosesEmpty")}</p> : (
              <BarList rows={a.diagnoses.map((d) => ({ key: d.code, value: d.count, label: <><span className="w-12 text-mono text-faint-foreground">{d.code}</span>{d.label}</> }))} />
            )}
          </Card>
        </div>
      </div>
    </>
  );
}
