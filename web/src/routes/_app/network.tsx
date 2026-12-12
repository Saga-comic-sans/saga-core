import { useMemo, useState } from "react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { Button as AriaButton } from "react-aria-components";
import { BrainIcon, CloudCheckIcon, FlowArrowIcon, HospitalIcon, WarningIcon } from "@phosphor-icons/react";
import { PageHeader, PageTitle } from "@/components/shell/page-header";
import { Button } from "@/components/ui/button";
import { Chip } from "@/components/ui/badges";
import { SearchField, Select } from "@/components/ui/fields";
import { SegmentedControl } from "@/components/ui/tabs";
import { ErrorState, Skeleton } from "@/components/ui/feedback";
import { PageLoader } from "@/components/brand/loader";
import { NetworkMap } from "@/components/network/network-map";
import { useNetworkHospitals as useHospitals } from "@/features/workflows";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import { useOutbreakNodes } from "@/features/surveillance";
import { useNodeIdentity } from "@/features/health";
import { HospitalDrawer, useWorkflows } from "@/features/workflows";
import { trainingLayer, useFederatedSession, useFederatedSessions } from "@/features/federated";
import { useMe } from "@/features/auth";
import { AddHospitalNode, RemoveHospitalNode } from "@/features/onboarding";
import { useCan, WHOLE_HOSPITAL } from "@/shared/lib/use-can";
import { BackupPanel } from "@/features/backups";
import type { Hospital } from "@/mocks/types";

export const Route = createFileRoute("/_app/network")({
  validateSearch: (s: Record<string, unknown>): { h?: string } => (typeof s.h === "string" ? { h: s.h } : {}),
  component: NetworkPage,
});

const sub = (h: Hospital) =>
  h.status === "local" ? `${h.node} · this hospital` : h.status === "offline" ? `${h.node} · last seen ${Math.round(h.lastSyncMin / 60)} h ago` : h.status === "syncing" ? `${h.node} · syncing ${h.syncProgress}%` : h.latencyMs != null ? `${h.node} · ${h.latencyMs} ms` : h.node;

function Glyph({ status }: { status: Hospital["status"] }) {
  if (status === "local") return <span className="size-3 rounded-[3px] bg-primary" />;
  return <span className={cx("size-2.5 rounded-full", status === "online" && "bg-primary", status === "syncing" && "bg-foreground", status === "offline" && "border-[1.5px] border-faint-foreground")} />;
}

function NetworkPage() {
  const { h } = Route.useSearch();
  const navigate = useNavigate();
  const t = useT();
  const { node } = useNodeIdentity();
  const [details, setDetails] = useState<string | null>(null);
  // "Send request" launches the first active workflow that asks other hospitals.
  const { data: wfs = [] } = useWorkflows();
  const sendable = wfs.find((w) => w.status === "active" && w.scope !== "internal");
  const { data: hospitals, isLoading, isError, refetch } = useHospitals();
  const can = useCan();
  const { data: outbreakNodes } = useOutbreakNodes(can("read", "patient", WHOLE_HOSPITAL));
  // Federated training layer: the running training (or the one picked), drawn over the same links.
  const { data: trainings = [] } = useFederatedSessions();
  const [trainingId, setTrainingId] = useState<string | null>(null);
  const shownTraining = trainingId ?? trainings.find((s) => s.status === "training")?.id ?? null;
  const { data: trainingDetail } = useFederatedSession(shownTraining ?? "");
  const training = shownTraining && trainingDetail ? trainingLayer(trainingDetail) : undefined;
  const trainingLabels = training && {
    coordinator: t("federated.map.coordinator"),
    sent: `${t("federated.map.label", { round: training.round, rounds: training.rounds })} ✓`,
    waiting: t("federated.map.label", { round: training.round, rounds: training.rounds }),
  };
  const alertLabel = t("surveillance.map.alert");
  const [selected, setSelected] = useState(h ?? "oran");
  const [q, setQ] = useState("");
  const [filter, setFilter] = useState("all");

  const list = useMemo(
    () =>
      (hospitals ?? []).filter(
        (x) => (filter === "all" || (filter === "online" ? x.status === "online" || x.status === "local" : x.status === "offline" || x.status === "syncing")) && (!q || `${x.name} ${x.wilaya}`.toLowerCase().includes(q.toLowerCase())),
      ),
    [hospitals, filter, q],
  );
  const sel = hospitals?.find((x) => x.id === selected);
  const isAdmin = !!useMe().data?.admin;
  const online = hospitals?.filter((x) => x.status === "online").length ?? 0;
  const issues = hospitals?.filter((x) => x.status === "offline" || x.status === "syncing").length ?? 0;

  return (
    <>
      <PageHeader title={<PageTitle k="nav.network" />}>
        <span title={isAdmin ? undefined : t("settings.adminOnly")}>
          <AddHospitalNode isDisabled={!isAdmin} />
        </span>
      </PageHeader>
      {isError && <ErrorState onRetry={() => refetch()} />}
      <div className="relative h-[calc(100dvh-130px)] min-h-[600px] overflow-hidden rounded-card border border-border">
        {isLoading && <div className="absolute inset-0 z-20 bg-muted"><PageLoader label="Connecting to the network" /></div>}
        {hospitals && (
          <NetworkMap hospitals={hospitals} selected={selected} onSelect={setSelected} alertNodes={outbreakNodes} alertLabel={alertLabel} training={training} trainingLabels={trainingLabels}>
            {trainings.length > 0 && (
              <section aria-label={t("federated.map.title")} className="glass-strong absolute bottom-20 right-4 z-10 flex w-[280px] flex-col gap-2.5 rounded-card p-3.5">
                <span className="flex items-center gap-2 text-body-strong"><BrainIcon size={16} />{t("federated.map.title")}</span>
                <Select
                  aria-label={t("federated.map.pick")}
                  selectedKey={shownTraining}
                  onSelectionChange={(k) => setTrainingId(String(k))}
                  placeholder={t("federated.map.none")}
                  options={trainings.map((s) => ({ id: s.id, label: `${s.title} · ${t("federated.sessions.round", { round: s.currentRound, rounds: s.rounds })}` }))}
                />
                {training && (
                  <div className="flex flex-col gap-1 text-meta text-muted-foreground">
                    <span className="flex items-center gap-2"><span className="h-0.5 w-5 bg-primary" />{t("federated.map.sent")}</span>
                    <span className="flex items-center gap-2"><span className="h-0 w-5 border-t-2 border-dashed border-primary" />{t("federated.map.waiting")}</span>
                  </div>
                )}
              </section>
            )}
            <aside className="glass-strong glass-specular absolute left-4 top-4 z-10 flex max-h-[42%] w-[calc(100%-32px)] flex-col sm:w-[344px] lg:max-h-[calc(100%-32px)] gap-3 rounded-card p-3 animate-fade-up" aria-label="Hospitals in network">
              <div className="flex items-center justify-between px-1 pt-1">
                <span className="flex items-center gap-2 text-section">Hospitals in network <Chip tone="neutral">{hospitals.length}</Chip></span>
              </div>
              <SearchField placeholder="Search hospital or wilaya…" value={q} onChange={setQ} />
              <SegmentedControl aria-label="Filter hospitals" value={filter} onChange={setFilter} className="w-full" items={[{ id: "all", label: `All ${hospitals.length}` }, { id: "online", label: `Online ${online}` }, { id: "issues", label: `Issues ${issues}` }]} />
              <ul className="-mx-1 flex flex-col gap-0.5 overflow-y-auto px-1">
                {list.map((x) => (
                  <li key={x.id}>
                    <AriaButton
                      onPress={() => setSelected(x.id)}
                      className={cx(
                        "flex w-full items-center gap-2.5 rounded-[10px] border px-2.5 py-2 text-left outline-none transition-colors data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring",
                        x.id === selected ? "border-border bg-card shadow-field" : "border-transparent data-[hovered]:bg-foreground/5",
                      )}
                    >
                      <Glyph status={x.status} />
                      <span className="flex min-w-0 flex-1 flex-col">
                        <span className={cx("flex items-center gap-1.5 truncate text-body-strong", x.status === "offline" && "text-muted-foreground")}>
                          {x.name}
                          {outbreakNodes?.has(x.node) ? <WarningIcon size={14} weight="fill" className="shrink-0 text-alert" aria-label={alertLabel} /> : null}
                        </span>
                        <span className="truncate text-meta text-faint-foreground">{sub(x)}</span>
                      </span>
                      <span className={cx("text-meta", x.status === "syncing" ? "text-foreground" : "text-faint-foreground")}>
                        {x.status === "local" ? "Now" : x.status === "syncing" ? "Syncing" : x.status === "offline" ? `${Math.round(x.lastSyncMin / 60)} h` : `${x.lastSyncMin} min`}
                      </span>
                    </AriaButton>
                  </li>
                ))}
              </ul>
              <p className="flex gap-2 px-1.5 pb-1 text-meta text-muted-foreground">
                <CloudCheckIcon size={16} className="shrink-0 text-primary" /> Local-first: records stay on {node} and sync with the network when links are up.
              </p>
            </aside>

            {sel && sel.status !== "local" && (
              <section key={sel.id} aria-label={`${sel.name} details`} className="glass-strong glass-specular absolute bottom-4 left-4 z-10 flex w-[calc(100%-32px)] flex-col sm:w-[320px] lg:bottom-auto lg:left-[376px] lg:top-4 gap-3 rounded-card p-4 animate-fade-up">
                <div className="flex items-center justify-between gap-2">
                  <span className="flex items-center gap-2 text-section"><HospitalIcon size={18} />{sel.name}</span>
                  {sel.status === "online" ? <Chip tone="green">Online</Chip> : sel.status === "syncing" ? <Chip tone="neutral">Syncing {sel.syncProgress}%</Chip> : <Chip tone="outline">Offline</Chip>}
                </div>
                <span className="text-meta text-muted-foreground">{sel.node} · {sel.city} · {sel.status === "offline" ? `last seen ${Math.round(sel.lastSyncMin / 60)} h ago` : `last sync ${sel.lastSyncMin} min ago${sel.latencyMs != null ? ` · ${sel.latencyMs} ms` : ""}`}</span>
                <div className="grid grid-cols-3 border-y border-separator py-3">
                  {[["Beds free", sel.beds.free], ["O− units", sel.oNegUnits], ["Ventilators", sel.ventilators]].map(([k, v]) => (
                    <div key={k as string} className="flex flex-col">
                      <span className="text-[22px] font-medium leading-7 tabular-nums">{sel.status === "offline" ? "—" : v}</span>
                      <span className="text-meta text-faint-foreground">{k}</span>
                    </div>
                  ))}
                </div>
                <span className="text-meta text-muted-foreground">Shares {sel.sharedResources} resources · {sel.sharedWorkflows} workflows with you</span>
                <div className="grid grid-cols-2 gap-2">
                  <Button size="sm" onPress={() => setDetails(sel.id)}>Hospital details</Button>
                  <Button size="sm" variant="primary" icon={FlowArrowIcon} isDisabled={!sendable} onPress={() => sendable && navigate({ to: "/workflows", search: { run: sendable.id, to: sel.id } })}>
                    {!sendable ? "No workflow to send" : sel.status === "offline" ? "Queue request" : "Send request"}
                  </Button>
                  {isAdmin && <RemoveHospitalNode node={sel.node} name={sel.name} />}
                </div>
              </section>
            )}

            <div className="glass-strong absolute bottom-7 right-4 z-10 flex items-center gap-4 rounded-full px-4 py-2 text-meta text-muted-foreground">
              {(["local", "online", "syncing", "offline"] as const).map((s) => (
                <span key={s} className="flex items-center gap-1.5"><Glyph status={s} />{s === "local" ? "This hospital" : s[0].toUpperCase() + s.slice(1)}</span>
              ))}
              <span className="flex items-center gap-1.5"><span className="h-px w-4 bg-faint-foreground" />Sync link</span>
              <span className="flex items-center gap-1.5"><span className="size-2.5 rounded-full border-2 border-alert" />{alertLabel}</span>
            </div>
          </NetworkMap>
        )}
        {isLoading && <Skeleton className="absolute left-4 top-4 h-[520px] w-[344px] rounded-card" />}
      </div>
      <BackupPanel />
      {details && <HospitalDrawer id={details} onClose={() => setDetails(null)} />}
    </>
  );
}
