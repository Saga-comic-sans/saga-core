import { ArrowCounterClockwiseIcon, DatabaseIcon, ShieldCheckIcon } from "@phosphor-icons/react";
import { Chip, StatusDot } from "@/components/ui/badges";
import { ErrorState, SkeletonLines } from "@/components/ui/feedback";
import { ago } from "@/lib/format";
import { useT } from "@/i18n";
import { useBackupOverview } from "../api/queries";
import { walTail } from "../api/mappers";
import type { BackupAgentStatus, BackupMeshEntry } from "../types";

export function BackupPanel() {
  const t = useT();
  const { data, isLoading, isError, refetch } = useBackupOverview();

  return (
    <section aria-label={t("backups.title")} className="mt-4 flex flex-col gap-4 rounded-card border border-border bg-card p-4">
      <header className="flex flex-col gap-1">
        <span className="flex items-center gap-2 text-section">
          <ShieldCheckIcon size={18} />
          {t("backups.title")}
        </span>
        <span className="text-meta text-muted-foreground">{t("backups.subtitle")}</span>
      </header>

      {isLoading && <SkeletonLines lines={4} />}
      {isError && <ErrorState onRetry={() => refetch()} />}

      {data && (
        <>
          {data.restored && (
            <div role="status" className="flex items-start gap-3 rounded-card border border-border bg-subtle p-3">
              <ArrowCounterClockwiseIcon size={20} className="mt-0.5 shrink-0" />
              <span className="text-body">{t("backups.restored", { timeline: data.timeline })}</span>
            </div>
          )}

          <ThisHospital node={data.node} agent={data.agent} />

          <div className="flex flex-col gap-2">
            <span className="text-label text-muted-foreground">{t("backups.network")}</span>
            {!data.pdReachable && <p className="text-meta text-muted-foreground">{t("backups.pdDown")}</p>}
            {data.pdReachable && data.hospitals.length === 0 && <p className="text-meta text-muted-foreground">{t("backups.none")}</p>}
            <ul className="grid gap-2 md:grid-cols-2 xl:grid-cols-3">
              {data.hospitals.map((h) => (
                <MeshCard key={h.node} entry={h} self={h.node === data.node} />
              ))}
            </ul>
          </div>
        </>
      )}
    </section>
  );
}

function ThisHospital({ node, agent }: { node: string; agent?: BackupAgentStatus }) {
  const t = useT();
  if (!agent) {
    return (
      <div className="flex items-center gap-2 text-body">
        <StatusDot tone="attention" />
        {t("backups.agentDown")}
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-2">
      <span className="flex flex-wrap items-center gap-2 text-label">
        {t("backups.thisNode", { node })}
        {agent.underReplicated ? <Chip tone="outline">{t("backups.underReplicated")}</Chip> : <Chip tone="neutral">{t("backups.protected")}</Chip>}
        {agent.queueSize > 0 && <Chip tone="outline">{t("backups.queue", { n: agent.queueSize })}</Chip>}
      </span>
      <ul className="flex flex-wrap gap-x-5 gap-y-1">
        {agent.replicas.map((r) => (
          <li key={r.node}>
            <StatusDot tone={r.lag === 0 ? "good" : "attention"} pulse={r.lag > 0}>
              {t("backups.copyAt", { node: r.node })} · {r.lag === 0 ? t("backups.inSync") : t("backups.behind", { n: r.lag })}
            </StatusDot>
          </li>
        ))}
      </ul>
      <span className="text-meta text-muted-foreground">
        {agent.lastBaseBackupAt ? t("backups.lastBase", { when: ago(agent.lastBaseBackupAt) }) : t("backups.noBase")}
      </span>
    </div>
  );
}

function MeshCard({ entry, self }: { entry: BackupMeshEntry; self: boolean }) {
  const t = useT();
  return (
    <li className="flex flex-col gap-1.5 rounded-card border border-border p-3">
      <span className="flex items-center gap-2 text-label">
        <DatabaseIcon size={16} />
        {entry.node}
        {self && <Chip tone="neutral">{t("backups.you")}</Chip>}
      </span>
      <span className="text-meta text-muted-foreground">
        {entry.latestBaseAt ? t("backups.lastBase", { when: ago(entry.latestBaseAt) }) : t("backups.noBase")}
      </span>
      <ul className="flex flex-col gap-0.5">
        {entry.replicas.map((r) => (
          <li key={r.node} className="text-meta">
            {t("backups.heldBy", { node: r.node })}
            {r.safeWal && <span className="text-muted-foreground"> · {t("backups.upTo", { wal: walTail(r.safeWal) ?? "" })}</span>}
          </li>
        ))}
      </ul>
    </li>
  );
}
