import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Button as AriaButton } from "react-aria-components";
import { BrainIcon, CpuIcon, FlowArrowIcon } from "@phosphor-icons/react";
import { PageHeader, PageTitle } from "@/components/shell/page-header";
import { Card } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Chip, StatusDot } from "@/components/ui/badges";
import { EmptyState, ErrorState, Skeleton, SkeletonLines } from "@/components/ui/feedback";
import { ago } from "@/lib/format";
import { useT } from "@/i18n";
import { useFederatedOverview, useFederatedSessions } from "../api/queries";
import { MODEL_KIND_LABEL, STATUS } from "../lib/labels";
import { SessionDrawer } from "./session-drawer";

/** Trainings this hospital coordinates or takes part in, the trainer of this node and what each hospital can train. */
export function FederatedPage() {
  const t = useT();
  const navigate = useNavigate();
  const overview = useFederatedOverview();
  const sessions = useFederatedSessions();
  const [open, setOpen] = useState<string | null>(null);
  const tr = overview.data?.trainer;
  return (
    <>
      <PageHeader title={<PageTitle k="nav.federated" />} />
      <div className="flex flex-col gap-4">
        <p className="max-w-3xl text-body text-muted-foreground">{t("federated.intro")}</p>

        <Card className="flex flex-wrap items-center gap-4 px-5 py-4">
          <CpuIcon size={20} />
          <span className="text-section">{t("federated.trainer.title")}</span>
          {overview.isLoading ? (
            <Skeleton className="h-5 w-40" />
          ) : overview.isError ? (
            <ErrorState onRetry={() => overview.refetch()} />
          ) : tr ? (
            <>
              <StatusDot tone={tr.available ? "good" : "neutral"}>{tr.available ? t("federated.trainer.ready") : t("federated.trainer.down")}</StatusDot>
              {tr.version && <Chip tone="neutral">{t("federated.trainer.version", { version: tr.version })}</Chip>}
              {tr.checkedAt && <span className="text-meta text-faint-foreground">{t("federated.trainer.checked", { ago: ago(tr.checkedAt) })}</span>}
              {tr.error && <span className="w-full text-meta text-muted-foreground">{tr.error}</span>}
            </>
          ) : null}
        </Card>

        <Card className="overflow-hidden">
          <div className="flex items-center justify-between px-5 pb-2 pt-4">
            <span className="text-section">{t("federated.sessions.title")}</span>
          </div>
          {sessions.isError && <ErrorState onRetry={() => sessions.refetch()} />}
          {sessions.isLoading && <div className="px-5 pb-4"><SkeletonLines lines={4} /></div>}
          {sessions.data?.length === 0 && (
            <EmptyState
              icon={BrainIcon}
              title={t("federated.sessions.empty")}
              description={t("federated.sessions.emptyHint")}
              action={<Button icon={FlowArrowIcon} onPress={() => navigate({ to: "/workflows" })}>{t("federated.sessions.launch")}</Button>}
            />
          )}
          <ul>
            {sessions.data?.map((s) => (
              <li key={s.id} className="border-t border-separator">
                <AriaButton onPress={() => setOpen(s.id)} className="flex w-full items-center gap-4 px-5 py-3.5 text-start outline-none data-[hovered]:bg-muted data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring">
                  <BrainIcon size={18} className="shrink-0 text-muted-foreground" />
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span className="truncate text-body-strong">{s.title}</span>
                    <span className="truncate text-meta text-faint-foreground">
                      {s.isOwn ? t("federated.sessions.youCoordinate") : t("federated.sessions.coordinator", { name: s.coordinator })} · {t(MODEL_KIND_LABEL[s.modelKind])} · {ago(s.updatedAt)}
                    </span>
                  </span>
                  <Chip tone="neutral">{t("federated.sessions.round", { round: s.currentRound, rounds: s.rounds })}</Chip>
                  <StatusDot tone={STATUS[s.status].tone} pulse={s.status === "training"}>{t(STATUS[s.status].label)}</StatusDot>
                </AriaButton>
              </li>
            ))}
          </ul>
        </Card>

        <Card className="overflow-hidden">
          <div className="px-5 pb-2 pt-4 text-section">{t("federated.capabilities.title")}</div>
          {overview.data?.capabilities.length === 0 && <p className="px-5 pb-4 text-body text-muted-foreground">{t("federated.capabilities.empty")}</p>}
          {!!overview.data?.capabilities.length && (
            <table className="w-full text-body">
              <thead className="text-meta text-faint-foreground">
                <tr className="border-t border-separator">
                  {(["hospital", "task", "model", "samples", "version"] as const).map((k) => (
                    <th key={k} className="px-5 py-2 text-start font-normal">{t(`federated.capabilities.${k}`)}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {overview.data.capabilities.map((c) => (
                  <tr key={c.key} className="border-t border-separator">
                    <td className="px-5 py-2.5">{c.hospital}{c.isSelf ? <span className="text-faint-foreground"> · {t("federated.capabilities.you")}</span> : null}<span className="block text-meta text-faint-foreground">{c.node}</span></td>
                    <td className="px-5 py-2.5">{c.task}</td>
                    <td className="px-5 py-2.5">{t(MODEL_KIND_LABEL[c.modelKind])}</td>
                    <td className="px-5 py-2.5 tabular-nums">{c.samples}</td>
                    <td className="px-5 py-2.5 font-mono text-meta">{c.trainerVersion}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Card>
      </div>
      {open && <SessionDrawer id={open} onClose={() => setOpen(null)} />}
    </>
  );
}
