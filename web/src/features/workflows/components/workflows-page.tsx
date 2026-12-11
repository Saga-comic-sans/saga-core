import { useMemo, useState } from "react";
import { getRouteApi, Link } from "@tanstack/react-router";
import { Button as AriaButton } from "react-aria-components";
import {
  ArchiveIcon,
  ArrowCounterClockwiseIcon,
  BroadcastIcon,
  ClockIcon,
  FlowArrowIcon,
  LightningIcon,
  PencilSimpleIcon,
  PlayIcon,
  PlusIcon,
  UsersThreeIcon,
  EyeIcon,
} from "@phosphor-icons/react";
import { PageHeader, PageTitle } from "@/components/shell/page-header";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Chip, StatusDot } from "@/components/ui/badges";
import { SearchField, Select } from "@/components/ui/fields";
import { Tabs } from "@/components/ui/tabs";
import { Tooltip } from "@/components/ui/overlays";
import { EmptyState, ErrorState, Skeleton, SkeletonLines } from "@/components/ui/feedback";
import { ago } from "@/lib/format";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import { useHospitals, useRequests, useWorkflows } from "../api/queries";
import { useCreateWorkflow, useSetWorkflowStatus } from "../api/mutations";
import { DANGER, DANGERS, RESOURCE_KIND, hospitalName, isLocal } from "../lib/workflows";
import type { Danger, Hospital, NetworkRequest, Workflow, WorkflowStatus, WorkflowsTab } from "../types";
import { Inbox, RequestList } from "./request-list";
import { ReviewDialog } from "./review-dialog";
import { RunDialog } from "./run-dialog";

const route = getRouteApi("/_app/workflows/");

const STATUS_FILTERS = [
  { status: "active", icon: FlowArrowIcon, label: "workflows.filter.active" },
  { status: "draft", icon: ClockIcon, label: "workflows.filter.draft" },
  { status: "archived", icon: ArchiveIcon, label: "workflows.filter.archived" },
] as const;

export function WorkflowsPage() {
  const t = useT();
  const search = route.useSearch();
  const navigate = route.useNavigate();
  const workflows = useWorkflows();
  const requests = useRequests();
  const { data: hospitals = [] } = useHospitals();
  const create = useCreateWorkflow();
  const [status, setStatus] = useState<WorkflowStatus>("active");
  const [q, setQ] = useState("");
  const [danger, setDanger] = useState<Danger | "all">("all");
  const [review, setReview] = useState<NetworkRequest | null>(null);
  const tab: WorkflowsTab = search.tab ?? "workflows";

  const wfs = workflows.data ?? [];
  const reqs = requests.data ?? [];
  const incoming = reqs.filter((r) => r.direction === "incoming");
  const outgoing = reqs.filter((r) => r.direction === "outgoing");
  const pendingIn = incoming.filter((r) => r.status === "pending");
  const count = (s: WorkflowStatus) => wfs.filter((w) => w.status === s).length;
  const shown = useMemo(() => {
    const needle = q.trim().toLowerCase();
    return wfs.filter((w) => w.status === status && (danger === "all" || w.danger === danger) && (!needle || `${w.title} ${w.code}`.toLowerCase().includes(needle)));
  }, [wfs, status, danger, q]);
  const running = search.run ? wfs.find((w) => w.id === search.run) : undefined;

  const newWorkflow = () => create.mutate(undefined, { onSuccess: (w) => navigate({ to: "/workflows/$id", params: { id: w.id }, search: {} }) });

  return (
    <>
      <PageHeader title={<PageTitle k="nav.workflows" />} />
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-separator">
          <Tabs
            aria-label={t("nav.workflows")}
            selectedKey={tab}
            onSelectionChange={(k) => navigate({ search: { tab: k === "workflows" ? undefined : (k as WorkflowsTab) } })}
            items={[
              { id: "workflows", label: t("workflows.tab.workflows"), count: count("active") || "·" },
              { id: "incoming", label: t("workflows.tab.incoming"), count: pendingIn.length },
              { id: "outgoing", label: t("workflows.tab.outgoing"), count: outgoing.length },
              { id: "history", label: t("workflows.tab.history") },
            ]}
          />
          <div className="flex items-center gap-2 pb-2">
            <Button variant="primary" icon={PlusIcon} onPress={newWorkflow} isDisabled={create.isPending}>{t("workflows.new")}</Button>
          </div>
        </div>

        {tab === "workflows" ? (
          <>
            {pendingIn.length > 0 ? <Inbox requests={pendingIn} hospitals={hospitals} onReview={setReview} /> : null}
            <div className="flex items-center gap-2">
              <SearchField aria-label={t("workflows.search")} placeholder={t("workflows.search")} value={q} onChange={setQ} className="flex-1" />
              <Select
                aria-label={t("workflows.dangerLevel")}
                className="w-48"
                selectedKey={danger}
                onSelectionChange={(k) => setDanger(String(k) as Danger | "all")}
                options={[{ id: "all", label: t("workflows.anyDanger") }, ...DANGERS.map((d) => ({ id: d, label: t(DANGER[d].label) }))]}
              />
            </div>
            <Card className="overflow-hidden">
              <div className="flex flex-wrap items-center gap-5 border-b border-border bg-muted px-5 py-3">
                {STATUS_FILTERS.map(({ status: s, icon: I, label }) => (
                  <AriaButton
                    key={s}
                    onPress={() => setStatus(s)}
                    aria-pressed={status === s}
                    className={cx("flex items-center gap-1.5 rounded-control text-body outline-none data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring", status === s ? "font-medium text-foreground" : "text-muted-foreground data-[hovered]:text-foreground")}
                  >
                    <I size={16} /> {t(label, { n: count(s) })}
                  </AriaButton>
                ))}
                <span className="ms-auto text-meta text-faint-foreground">{t("workflows.listHint")}</span>
              </div>
              {workflows.isError ? <ErrorState onRetry={() => workflows.refetch()} /> : null}
              {workflows.isPending
                ? Array.from({ length: 5 }, (_, i) => (
                    <div key={i} className="flex items-center gap-4 border-b border-separator px-5 py-4">
                      <Skeleton className="size-5" />
                      <SkeletonLines lines={2} className="flex-1" />
                      <Skeleton className="h-8 w-24" />
                    </div>
                  ))
                : null}
              {workflows.isSuccess && shown.length === 0 ? (
                <EmptyState
                  icon={FlowArrowIcon}
                  title={t("workflows.empty")}
                  description={t("workflows.emptyHint")}
                  action={<Button icon={PlusIcon} onPress={newWorkflow} isDisabled={create.isPending}>{t("workflows.new")}</Button>}
                />
              ) : null}
              <ul>
                {shown.map((w, i) => (
                  <WorkflowRow key={w.id} w={w} hospitals={hospitals} isLast={i === shown.length - 1} onRun={() => navigate({ search: { tab: search.tab, run: w.id } })} />
                ))}
              </ul>
            </Card>
          </>
        ) : (
          <RequestList
            tab={tab}
            requests={tab === "incoming" ? incoming : tab === "outgoing" ? outgoing : reqs.filter((r) => r.status !== "pending")}
            hospitals={hospitals}
            isPending={requests.isPending}
            isError={requests.isError}
            onRetry={() => requests.refetch()}
            onReview={setReview}
          />
        )}
      </div>
      {running ? <RunDialog workflow={running} hospitals={hospitals} preselect={search.to} onClose={() => navigate({ search: { tab: search.tab } })} /> : null}
      {review ? <ReviewDialog request={review} workflow={wfs.find((w) => w.id === review.workflowId)} hospitals={hospitals} onClose={() => setReview(null)} /> : null}
    </>
  );
}

interface WorkflowRowProps {
  w: Workflow;
  hospitals: Hospital[];
  isLast: boolean;
  onRun: () => void;
}

function WorkflowRow({ w, hospitals, isLast, onRun }: WorkflowRowProps) {
  const t = useT();
  const setStatus = useSetWorkflowStatus();
  const d = DANGER[w.danger];
  const kind = RESOURCE_KIND[w.resourceType];
  const local = isLocal(w, hospitals);
  const targets = w.targets === "all" ? t("workflows.targets.all") : t("workflows.targets.n", { n: w.targets.length });
  return (
    <li className={cx("flex items-center gap-4 px-5 py-3.5 transition-colors hover:bg-muted", !isLast && "border-b border-separator")}>
      {w.status === "draft" ? (
        <ClockIcon size={18} className="text-faint-foreground" />
      ) : w.status === "archived" ? (
        <ArchiveIcon size={18} className="text-faint-foreground" />
      ) : (
        <FlowArrowIcon size={18} className="text-primary" weight="bold" />
      )}
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="flex items-center gap-2.5">
          <Link to="/workflows/$id" params={{ id: w.id }} className="truncate text-section hover:underline hover:decoration-input hover:underline-offset-4">{w.title}</Link>
          <StatusDot tone={d.tone}>{t(d.label)}</StatusDot>
          {local ? null : <Chip tone="outline">{t("workflows.received")}</Chip>}
        </div>
        <div className="flex items-center gap-1.5 truncate text-meta text-faint-foreground">
          <kind.icon size={13} /> {w.resource} <span>·</span> <BroadcastIcon size={13} /> {targets} <span>·</span> {w.code} ·{" "}
          {t("workflows.definedBy", { hospital: hospitalName(hospitals, w.definedBy) })} · {t("workflows.updated", { ago: ago(w.updatedAt) })}
        </div>
      </div>
      <span className="flex items-center gap-1.5 text-meta text-muted-foreground">
        <UsersThreeIcon size={14} />
        {w.roles.length === 1 ? w.roles[0] : t("workflows.roles", { n: w.roles.length })}
      </span>
      <span className="flex w-20 items-center gap-1.5 text-meta text-muted-foreground">
        <LightningIcon size={14} />
        {w.runs ? t("workflows.runs", { n: w.runs }) : "—"}
      </span>
      <RowAction w={w} isLocal={local} isBusy={setStatus.isPending} onRun={onRun} onRestore={() => setStatus.mutate({ id: w.id, status: "active" })} />
    </li>
  );
}

interface RowActionProps {
  w: Workflow;
  isLocal: boolean;
  isBusy: boolean;
  onRun: () => void;
  onRestore: () => void;
}

function RowAction({ w, isLocal, isBusy, onRun, onRestore }: RowActionProps) {
  const t = useT();
  if (w.status === "active") {
    if (isLocal) return <Button size="sm" icon={PlayIcon} onPress={onRun}>{t("workflows.run")}</Button>;
    return (
      <Tooltip content={t("workflows.runOnlyOwn")}>
        <Link to="/workflows/$id" params={{ id: w.id }}><Button size="sm" variant="ghost" icon={EyeIcon}>{t("workflows.open")}</Button></Link>
      </Tooltip>
    );
  }
  if (w.status === "archived" && isLocal) {
    return <Button size="sm" variant="ghost" icon={ArrowCounterClockwiseIcon} isDisabled={isBusy} onPress={onRestore}>{t("workflows.restore")}</Button>;
  }
  return (
    <Link to="/workflows/$id" params={{ id: w.id }}>
      <Button size="sm" variant="ghost" icon={isLocal ? PencilSimpleIcon : EyeIcon}>{w.status === "draft" ? t("workflows.editDraft") : t("workflows.open")}</Button>
    </Link>
  );
}
