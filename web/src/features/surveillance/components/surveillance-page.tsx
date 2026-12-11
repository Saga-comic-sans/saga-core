import { getRouteApi } from "@tanstack/react-router";
import { toast } from "sonner";
import { ArrowClockwiseIcon, InfoIcon } from "@phosphor-icons/react";
import { PageHeader, PageTitle } from "@/components/shell/page-header";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { ErrorState, Skeleton } from "@/components/ui/feedback";
import { useT } from "@/i18n";
import { useScanSurveillance } from "../api/mutations";
import { useSignals } from "../api/queries";
import { AlertsCard } from "./alerts-card";
import { SignalCard } from "./signal-card";

const route = getRouteApi("/_app/surveillance");

/**
 * Outbreak surveillance of this hospital: its alerts and the trend of each watched syndrome. The
 * detector runs on the node; this page only reads it, polling instead of a live stream.
 */
export function SurveillancePage() {
  const t = useT();
  const navigate = route.useNavigate();
  const { state = "live" } = route.useSearch();
  const signals = useSignals();
  const scan = useScanSurveillance();

  const runScan = () =>
    scan.mutate(undefined, {
      onSuccess: (r) => toast(t("surveillance.scan.done", { opened: r.opened, updated: r.updated, resolved: r.resolved })),
    });

  return (
    <>
      <PageHeader title={<PageTitle k="nav.surveillance" />} />
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <p className="text-body text-muted-foreground">{t("surveillance.intro")}</p>
          <Button icon={ArrowClockwiseIcon} isDisabled={scan.isPending} onPress={runScan}>
            {scan.isPending ? t("surveillance.scanning") : t("surveillance.scan")}
          </Button>
        </div>

        <Card className="flex items-start gap-3 bg-muted p-5">
          <InfoIcon size={20} className="mt-0.5 shrink-0 text-muted-foreground" aria-hidden />
          <div className="flex flex-col gap-0.5">
            <p className="text-body-strong">{t("surveillance.localOnly.title")}</p>
            <p className="text-meta text-muted-foreground">{t("surveillance.localOnly.body")}</p>
          </div>
        </Card>

        <AlertsCard state={state} onStateChange={(s) => navigate({ search: s === "all" ? { state: "all" } : {}, replace: true })} />

        <section aria-labelledby="surveillance-signals" className="flex flex-col gap-3">
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <h2 id="surveillance-signals" className="text-section">{t("surveillance.signals.title")}</h2>
            <p className="text-meta text-faint-foreground">{t("surveillance.signals.hint")}</p>
          </div>
          {signals.isPending ? (
            <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
              {[0, 1, 2].map((i) => (
                <Skeleton key={i} className="h-[180px] rounded-card" />
              ))}
            </div>
          ) : signals.isError ? (
            <Card>
              <ErrorState description={signals.error.message} onRetry={() => signals.refetch()} />
            </Card>
          ) : (
            <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
              {signals.data.map((s) => (
                <SignalCard key={s.syndrome} signal={s} />
              ))}
            </div>
          )}
        </section>
      </div>
    </>
  );
}
