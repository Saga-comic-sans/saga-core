import { useMemo, useState } from "react";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { Button as AriaButton } from "react-aria-components";
import {
  ArchiveIcon,
  ArrowCounterClockwiseIcon,
  ArrowRightIcon,
  BroadcastIcon,
  ClockIcon,
  FlowArrowIcon,
  LightningIcon,
  ListBulletsIcon,
  PencilSimpleIcon,
  PlayIcon,
  PlusIcon,
  StackIcon,
  UsersThreeIcon,
  WarningOctagonIcon,
} from "@phosphor-icons/react";
import { PageHeader, PageTitle } from "@/components/shell/page-header";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Chip, StatusDot } from "@/components/ui/badges";
import { SearchField, Select } from "@/components/ui/fields";
import { Tabs } from "@/components/ui/tabs";
import { EmptyState, ErrorState, Skeleton, SkeletonLines } from "@/components/ui/feedback";
import { ExecuteDialog, ReviewDialog } from "@/components/workflows/dialogs";
import { RunLogDrawer, useCreateWorkflow, useFulfilRequest, useNetworkHospitals, useRequests, useSetWorkflowStatus, useWorkflows } from "@/features/workflows";
import { useNow } from "@/hooks/use-now";
import { DANGER, REQUEST_STATUS, RESOURCE_KIND_ICON, targetsLabel } from "@/lib/workflows";
import { ago, countdown } from "@/lib/format";
import { cx } from "@/lib/cx";
import type { NetworkRequest, Workflow } from "@/features/workflows";
import { useCan } from "@/shared/lib/use-can";

export const Route = createFileRoute("/_app/workflows/")({
  validateSearch: (s: Record<string, unknown>): { run?: string; tab?: string; to?: string } => ({
    ...(typeof s.run === "string" ? { run: s.run } : {}),
    ...(typeof s.tab === "string" ? { tab: s.tab } : {}),
    ...(typeof s.to === "string" ? { to: s.to } : {}),
  }),
  component: WorkflowsPage,
});

function WorkflowsPage() {
  const search = Route.useSearch();
  const navigate = useNavigate({ from: "/workflows/" });
  const workflows = useWorkflows();
  const requests = useRequests();
  const create = useCreateWorkflow();
  const [status, setStatus] = useState<Workflow["status"]>("active");
  const [q, setQ] = useState("");
  const [danger, setDanger] = useState("all");
  const [review, setReview] = useState<NetworkRequest | null>(null);
  const tab = search.tab ?? "workflows";

  const wfs = workflows.data ?? [];
  const reqs = requests.data ?? [];
  const pendingIn = reqs.filter((r) => waitsHere(r) && r.status === "pending");
  const count = (s: Workflow["status"]) => wfs.filter((w) => w.status === s).length;
  const shown = useMemo(() => wfs.filter((w) => w.status === status && (danger === "all" || w.danger === danger) && (!q || w.title.toLowerCase().includes(q.toLowerCase()) || w.code.toLowerCase().includes(q.toLowerCase()))), [wfs, status, danger, q]);
  const running = search.run ? wfs.find((w) => w.id === search.run) : undefined;

  const can = useCan();
  const newWorkflow = () => create.mutate(undefined, { onSuccess: (w) => navigate({ to: "/workflows/$id", params: { id: w.id } }) });

  return (
    <>
      <PageHeader title={<PageTitle k="nav.workflows" />} />
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-separator">
          <Tabs
            aria-label="Workflows"
            selectedKey={tab}
            onSelectionChange={(t) => navigate({ search: { tab: t } })}
            items={[
              { id: "workflows", label: "Workflows", count: count("active") || "·" },
              { id: "incoming", label: "Incoming", count: pendingIn.length },
              { id: "outgoing", label: "Outgoing", count: reqs.filter((r) => r.direction === "outgoing").length },
              { id: "history", label: "History" },
            ]}
          />
          <div className="flex items-center gap-2 pb-2">
            {can("create", "workflow") && <Button icon={StackIcon} onPress={newWorkflow}>From template</Button>}
            {can("create", "workflow") && <Button variant="primary" icon={PlusIcon} onPress={newWorkflow} isDisabled={create.isPending}>New workflow</Button>}
          </div>
        </div>

        {tab === "workflows" && (
          <>
            {pendingIn.length > 0 && <Inbox requests={pendingIn} onReview={setReview} />}
            <div className="flex items-center gap-2">
              <SearchField placeholder="Search workflows by name or code…" value={q} onChange={setQ} className="flex-1" />
              <Select aria-label="Danger level" className="w-48" selectedKey={danger} onSelectionChange={(k) => setDanger(String(k))} options={[{ id: "all", label: "Any danger level" }, ...Object.entries(DANGER).map(([id, d]) => ({ id, label: d.label }))]} />
            </div>
            <Card className="overflow-hidden">
              <div className="flex items-center gap-5 border-b border-border bg-muted px-5 py-3">
                {([["active", FlowArrowIcon, "Active"], ["draft", ClockIcon, "Draft"], ["archived", ArchiveIcon, "Archived"]] as const).map(([s, I, l]) => (
                  <AriaButton key={s} onPress={() => setStatus(s)} aria-pressed={status === s} className={cx("flex items-center gap-1.5 rounded-control text-body outline-none data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring", status === s ? "font-medium text-foreground" : "text-muted-foreground data-[hovered]:text-foreground")}>
                    <I size={16} /> {count(s)} {l}
                  </AriaButton>
                ))}
                <span className="ml-auto text-meta text-faint-foreground">Defined by network admins · visible to every hospital</span>
              </div>
              {workflows.isError && <ErrorState onRetry={() => workflows.refetch()} />}
              {workflows.isLoading && Array.from({ length: 5 }, (_, i) => <div key={i} className="flex items-center gap-4 border-b border-separator px-5 py-4"><Skeleton className="size-5" /><SkeletonLines lines={2} className="flex-1" /><Skeleton className="h-8 w-24" /></div>)}
              {!workflows.isLoading && shown.length === 0 && <EmptyState icon={FlowArrowIcon} title="No workflow here" description="Create one to define how hospitals ask each other for help." />}
              <ul>
                {shown.map((w, i) => <WorkflowRow key={w.id} w={w} last={i === shown.length - 1} onRun={() => navigate({ search: { run: w.id } })} />)}
              </ul>
            </Card>
          </>
        )}
        {tab === "incoming" && <RequestList requests={reqs.filter(waitsHere)} loading={requests.isLoading} onReview={setReview} />}
        {tab === "outgoing" && <RequestList requests={reqs.filter((r) => r.direction === "outgoing")} loading={requests.isLoading} />}
        {tab === "history" && <RequestList requests={reqs.filter((r) => r.status !== "pending")} loading={requests.isLoading} />}
      </div>
      {running && <ExecuteDialog workflow={running} preselect={search.to} onClose={() => navigate({ search: { tab: search.tab } })} />}
      {review && <ReviewDialog request={review} workflow={wfs.find((w) => w.id === review.workflowId)} onClose={() => setReview(null)} />}
    </>
  );
}

function WorkflowRow({ w, last, onRun }: { w: Workflow; last: boolean; onRun: () => void }) {
  const can = useCan();
  const setStatus = useSetWorkflowStatus();
  const d = DANGER[w.danger];
  const RI = RESOURCE_KIND_ICON[w.resourceType];
  return (
    <li className={cx("flex items-center gap-4 px-5 py-3.5 transition-colors hover:bg-muted", !last && "border-b border-separator")}>
      {w.status === "draft" ? <ClockIcon size={18} className="text-faint-foreground" /> : w.status === "archived" ? <ArchiveIcon size={18} className="text-faint-foreground" /> : <FlowArrowIcon size={18} className="text-primary" weight="bold" />}
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="flex items-center gap-2.5">
          <Link to="/workflows/$id" params={{ id: w.id }} className="truncate text-section hover:underline hover:decoration-input hover:underline-offset-4">{w.title}</Link>
          <StatusDot tone={d.tone}>{d.label}</StatusDot>
        </div>
        <div className="flex items-center gap-1.5 truncate text-meta text-faint-foreground">
          <RI size={13} /> {w.resource} <span>·</span> <BroadcastIcon size={13} /> {targetsLabel(w)} <span>·</span> {w.code} · {w.status === "draft" ? "draft by" : "defined by"} {w.definedBy} · updated {ago(w.updatedAt)}
        </div>
      </div>
      <span className="flex items-center gap-1.5 text-meta text-muted-foreground"><UsersThreeIcon size={14} />{w.roles.length === 1 ? w.roles[0] : `${w.roles.length} roles`}</span>
      <span className="flex w-20 items-center gap-1.5 text-meta text-muted-foreground"><LightningIcon size={14} />{w.runs ? `${w.runs} run${w.runs > 1 ? "s" : ""}` : "—"}</span>
      {w.own && w.status === "active" && <Button size="sm" variant="ghost" icon={ArchiveIcon} isDisabled={setStatus.isPending} onPress={() => setStatus.mutate({ id: w.id, status: "archived" })}>Archive</Button>}
      {w.own && w.status === "archived" && <Button size="sm" variant="ghost" icon={ArrowCounterClockwiseIcon} isDisabled={setStatus.isPending} onPress={() => setStatus.mutate({ id: w.id, status: "active" })}>Restore</Button>}
      {w.status === "active" ? (
        can("create", "workflow", undefined, true) && <Button size="sm" icon={PlayIcon} onPress={onRun}>Execute</Button>
      ) : (
        <Link to="/workflows/$id" params={{ id: w.id }}><Button size="sm" variant="ghost" icon={PencilSimpleIcon}>{w.status === "draft" ? "Edit draft" : "Open"}</Button></Link>
      )}
    </li>
  );
}

function Inbox({ requests, onReview }: { requests: NetworkRequest[]; onReview: (r: NetworkRequest) => void }) {
  const now = useNow(1000);
  return (
    <Card className="overflow-hidden" aria-label="Waiting for your answer">
      <div className="flex items-center justify-between px-5 pb-2 pt-4">
        <span className="flex items-center gap-2.5">
          <span className="relative flex size-2"><span className="absolute inset-0 animate-sync-pulse rounded-full bg-alert" /><span className="relative size-2 rounded-full bg-alert" /></span>
          <span className="text-section">Waiting for your answer</span>
          <span className="text-meta text-faint-foreground">{requests.length} request{requests.length > 1 ? "s" : ""} from the network</span>
        </span>
        <Link to="/workflows" search={{ tab: "incoming" }} className="flex items-center gap-1 text-body-strong hover:underline">All incoming <ArrowRightIcon size={14} /></Link>
      </div>
      {requests.map((r) => {
        const c = countdown(r.dueAt, now);
        const crit = r.danger === "critical";
        return (
          <div key={r.id} className="flex items-center gap-3.5 border-t border-separator px-5 py-3">
            <span className={cx("flex size-9 items-center justify-center rounded-control", crit ? "bg-alert-soft text-alert" : "bg-subtle")}>
              <WarningOctagonIcon size={18} />
            </span>
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="truncate text-body-strong">{r.title}</span>
              <span className="truncate text-meta text-faint-foreground">{r.detail} · {ago(r.createdAt)}</span>
            </span>
            <Chip tone={crit || c.overdue ? "alert" : "neutral"} icon={<ClockIcon size={13} />}>
              <span className="tabular-nums">{c.overdue ? `Overdue ${c.text}` : `Answer within ${c.text}`}</span>
            </Chip>
            <Button size="sm" variant="primary" onPress={() => onReview(r)}>Review request</Button>
          </div>
        );
      })}
    </Card>
  );
}

/** Runs this hospital must answer: sent by another hospital, or internal ones launched here. */
const waitsHere = (r: NetworkRequest) => r.direction === "incoming" || r.internal;

function RequestList({ requests, loading, onReview }: { requests: NetworkRequest[]; loading: boolean; onReview?: (r: NetworkRequest) => void }) {
  const { data: hospitals = [] } = useNetworkHospitals();
  const fulfil = useFulfilRequest();
  const [logOf, setLogOf] = useState<NetworkRequest | null>(null);
  const name = (id: string) => hospitals.find((h) => h.id === id)?.name ?? id;
  if (loading) return <Card className="p-6"><SkeletonLines lines={6} /></Card>;
  if (!requests.length) return <Card><EmptyState icon={FlowArrowIcon} title="Nothing yet" description="Requests between hospitals show up here with their status." /></Card>;
  return (
    <Card className="divide-y divide-separator overflow-hidden">
      {requests.map((r) => {
        const st = REQUEST_STATUS[r.status];
        return (
          <div key={r.id} className="flex items-center gap-4 px-5 py-3.5">
            <StatusDot tone={DANGER[r.danger].tone} className="w-24">{DANGER[r.danger].label}</StatusDot>
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="truncate text-body-strong">{r.title}</span>
              <span className="truncate text-meta text-faint-foreground">
                {r.direction === "incoming" ? `From ${name(r.fromHospitalId)}` : r.internal && !r.toHospitalIds.length ? "Inside this hospital" : `To ${[...(r.internal ? ["this hospital"] : []), ...r.toHospitalIds.map(name)].join(", ")}`} · {ago(r.createdAt)}{r.responder ? ` · answered by ${r.responder}` : ""}{r.note ? ` · “${r.note}”` : ""}
              </span>
            </span>
            <StatusDot tone={st.tone} pulse={r.status === "pending"}>{st.label}</StatusDot>
            {onReview && r.status === "pending" && <Button size="sm" variant="primary" onPress={() => onReview(r)}>Review</Button>}
            {r.direction === "outgoing" && r.status === "accepted" && <Button size="sm" onPress={() => fulfil.mutate(r.id)} isDisabled={fulfil.isPending}>Mark fulfilled</Button>}
            <Button size="sm" variant="ghost" icon={ListBulletsIcon} onPress={() => setLogOf(r)}>Log</Button>
          </div>
        );
      })}
      {logOf && <RunLogDrawer request={logOf} onClose={() => setLogOf(null)} />}
    </Card>
  );
}
