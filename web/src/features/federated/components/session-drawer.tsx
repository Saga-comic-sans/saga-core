import { StopCircleIcon } from "@phosphor-icons/react";
import { Drawer } from "@/components/ui/overlays";
import { Button } from "@/components/ui/button";
import { Chip, StatusDot } from "@/components/ui/badges";
import { ErrorState, SkeletonLines } from "@/components/ui/feedback";
import { ago } from "@/lib/format";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import { useFederatedSession } from "../api/queries";
import { useCancelFederatedSession } from "../api/mutations";
import { FAILURE_LABEL, JOB_STATUS, MODEL_KIND_LABEL, PROTOCOL_LABEL, STATUS, aucPercent, duration } from "../lib/labels";
import { trainingLayer } from "../lib/training-layer";

/** One training: hospitals and their round, the global model per round, the comparison and this node's trainer jobs. */
export function SessionDrawer({ id, onClose }: { id: string; onClose: () => void }) {
  const t = useT();
  const { data, isLoading, isError, refetch } = useFederatedSession(id);
  const cancel = useCancelFederatedSession();
  const s = data?.session;
  const layer = data && trainingLayer(data);
  const c = s?.comparison;
  return (
    <Drawer isOpen onOpenChange={(o) => !o && onClose()} title={s?.title ?? t("nav.federated")} width={520}>
      {isError && <ErrorState onRetry={() => refetch()} />}
      {isLoading && <SkeletonLines lines={10} />}
      {data && s && layer && c && (
        <div className="flex flex-col gap-6">
          <div className="flex flex-col gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <StatusDot tone={STATUS[s.status].tone} pulse={s.status === "training"}>{t(STATUS[s.status].label)}</StatusDot>
              <Chip tone="neutral">{t("federated.sessions.round", { round: s.currentRound, rounds: s.rounds })}</Chip>
              <Chip tone="neutral">{t(MODEL_KIND_LABEL[s.modelKind])}</Chip>
              <Chip tone="neutral">{t(PROTOCOL_LABEL[s.protocol])}</Chip>
            </div>
            <span className="text-meta text-muted-foreground">
              {s.isOwn ? t("federated.sessions.youCoordinate") : t("federated.sessions.coordinator", { name: s.coordinator })} · {s.task} · {ago(s.updatedAt)}
            </span>
            {s.failureReason && <span className="text-body text-muted-foreground">{t(FAILURE_LABEL[s.failureReason])}</span>}
            <div className="h-1.5 overflow-hidden rounded-full bg-subtle" aria-hidden>
              <div className="h-full bg-primary transition-[width]" style={{ width: `${Math.min(100, (s.currentRound / Math.max(1, s.rounds)) * 100)}%` }} />
            </div>
          </div>

          <section className="flex flex-col gap-2">
            <h3 className="text-label text-faint-foreground">{t("federated.detail.participants")}</h3>
            <ul className="flex flex-col divide-y divide-separator rounded-panel border border-border">
              {data.participants.map((p) => {
                const st = layer.nodes[p.node];
                return (
                  <li key={p.hospitalId} className="flex items-center gap-3 px-3 py-2.5">
                    <span className={cx("size-2 rounded-full", st === "coordinator" ? "bg-foreground" : st === "sent" ? "bg-primary" : "border border-faint-foreground")} />
                    <span className="flex min-w-0 flex-1 flex-col">
                      <span className="truncate text-body-strong">{p.hospital}{p.isSelf ? ` · ${t("federated.capabilities.you")}` : ""}</span>
                      <span className="text-meta text-faint-foreground">
                        {p.node}{p.samples != null ? ` · ${t("federated.detail.samples", { n: p.samples })}` : ""}
                      </span>
                    </span>
                    <span className="text-meta text-muted-foreground">
                      {st === "coordinator" ? t("federated.map.coordinator") : st === "sent" ? t("federated.detail.sent", { round: s.currentRound }) : t("federated.detail.waiting", { round: s.currentRound })}
                    </span>
                  </li>
                );
              })}
            </ul>
          </section>

          <section className="flex flex-col gap-2">
            <h3 className="text-label text-faint-foreground">{t("federated.detail.comparison")}</h3>
            <dl className="grid grid-cols-3 gap-x-4 gap-y-2 rounded-panel border border-border px-4 py-3 text-body">
              <span />
              <dt className="text-meta text-faint-foreground">{t("federated.detail.alone")}</dt>
              <dt className="text-meta text-faint-foreground">{t("federated.detail.federated")}</dt>
              <dt className="text-meta text-muted-foreground">{t("federated.detail.holdout")}</dt>
              <dd className="tabular-nums">{c.aloneHoldoutAuc != null ? aucPercent(c.aloneHoldoutAuc) : "—"}</dd>
              <dd className="tabular-nums text-body-strong">{c.federatedHoldoutAuc != null ? aucPercent(c.federatedHoldoutAuc) : "—"}</dd>
              <dt className="text-meta text-muted-foreground">{t("federated.detail.test")}</dt>
              <dd className="tabular-nums">{c.aloneTestAuc != null ? aucPercent(c.aloneTestAuc) : "—"}</dd>
              <dd className="tabular-nums text-body-strong">{c.federatedTestAuc != null ? aucPercent(c.federatedTestAuc) : "—"}</dd>
            </dl>
            <span className="text-meta text-muted-foreground">
              {c.error ? c.error : c.isScoring ? t("federated.detail.scoring") : c.predicted ? t("federated.detail.predicted", { n: c.predicted }) : ""}
            </span>
          </section>

          <section className="flex flex-col gap-2">
            <h3 className="text-label text-faint-foreground">{t("federated.detail.rounds")}</h3>
            {data.models.length === 0 ? (
              <span className="text-meta text-muted-foreground">{t("federated.detail.noModel")}</span>
            ) : (
              <ol className="flex flex-col gap-1.5">
                {data.models.map((m) => (
                  <li key={m.id} className="flex items-center gap-3 text-body">
                    <span className="w-16 text-meta text-muted-foreground">{m.isFinal ? t("federated.detail.final") : `#${m.round}`}</span>
                    <span className="h-2 flex-1 overflow-hidden rounded-full bg-subtle">
                      <span className="block h-full bg-primary" style={{ width: `${(m.holdoutAuc ?? 0) * 100}%` }} />
                    </span>
                    <span className="w-16 text-end tabular-nums">{m.holdoutAuc != null ? aucPercent(m.holdoutAuc) : "—"}</span>
                  </li>
                ))}
              </ol>
            )}
          </section>

          <section className="flex flex-col gap-2">
            <h3 className="text-label text-faint-foreground">{t("federated.detail.jobs")}</h3>
            {data.jobs.length === 0 && <span className="text-meta text-muted-foreground">{t("federated.detail.noJobs")}</span>}
            {data.jobs.map((j) => (
              <details key={j.id} className="rounded-panel border border-border px-3 py-2">
                <summary className="flex cursor-pointer items-center gap-2 text-body">
                  <span className="font-mono">{j.command}</span>
                  <StatusDot tone={JOB_STATUS[j.status].tone} pulse={j.status === "running"}>{t(JOB_STATUS[j.status].label)}</StatusDot>
                  <span className="ms-auto text-meta text-faint-foreground">{j.durationMs != null ? duration(j.durationMs) : ago(j.startedAt)}</span>
                </summary>
                {(j.error || j.logTail) && <pre className="mt-2 max-h-48 overflow-auto whitespace-pre-wrap rounded-control bg-muted p-2 font-mono text-[11px] leading-4 text-muted-foreground">{j.error || j.logTail}</pre>}
              </details>
            ))}
          </section>

          {s.canCancel && (
            <Button icon={StopCircleIcon} isDisabled={cancel.isPending} onPress={() => cancel.mutate(s.id)}>{t("federated.cancel.button")}</Button>
          )}
        </div>
      )}
    </Drawer>
  );
}
