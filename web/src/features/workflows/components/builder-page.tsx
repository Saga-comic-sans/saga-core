import { useCallback, useEffect, useMemo, useState } from "react";
import { getRouteApi, Link, useNavigate } from "@tanstack/react-router";
import { applyNodeChanges, Background, BackgroundVariant, MiniMap, ReactFlow, ReactFlowProvider, useReactFlow, type Edge, type Node, type NodeChange } from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { Button as AriaButton } from "react-aria-components";
import { toast } from "sonner";
import { ArchiveIcon, ArrowsOutSimpleIcon, BroadcastIcon, CaretRightIcon, CursorIcon, HandIcon, MinusIcon, PlayIcon, PlusIcon, type Icon } from "@phosphor-icons/react";
import { PageHeader } from "@/components/shell/page-header";
import { Button } from "@/components/ui/button";
import { Chip } from "@/components/ui/badges";
import { Tooltip } from "@/components/ui/overlays";
import { ErrorState } from "@/components/ui/feedback";
import { PageLoader } from "@/components/brand/loader";
import { ago } from "@/lib/format";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import { useHospitals, useWorkflow } from "../api/queries";
import { useSaveWorkflow, useSetWorkflowStatus } from "../api/mutations";
import { FLOW_KINDS, NODE_META, hospitalName, isLocal } from "../lib/workflows";
import type { FlowKind, FlowNode, Hospital, Workflow } from "../types";
import { FlowCard, type FlowData } from "./flow-card";
import { Inspector } from "./inspector";

const route = getRouteApi("/_app/workflows/$id");

const EDGES: [string, string][] = [["trigger", "data"], ["executors", "data"], ["data", "resource"], ["data", "targets"], ["resource", "danger"], ["targets", "danger"], ["danger", "response"]];
const nodeTypes = { card: FlowCard };

export function WorkflowBuilderPage() {
  const t = useT();
  const { id } = route.useParams();
  const { data, isPending, isError, refetch } = useWorkflow(id);
  const hospitals = useHospitals();
  if (isError) return (<><PageHeader title={t("nav.workflows")} /><ErrorState onRetry={() => refetch()} /></>);
  if (isPending || hospitals.isPending) return (<><PageHeader title={t("nav.workflows")} /><PageLoader label={t("workflows.builder.opening")} /></>);
  return (
    <ReactFlowProvider>
      <Builder key={`${data.id}-${data.version}`} initial={data} hospitals={hospitals.data ?? []} />
    </ReactFlowProvider>
  );
}

function Builder({ initial, hospitals }: { initial: Workflow; hospitals: Hospital[] }) {
  const t = useT();
  const [wf, setWf] = useState(initial);
  const [isDirty, setDirty] = useState(false);
  const [selected, setSelected] = useState<string | null>("danger");
  const [isPan, setPan] = useState(false);
  const save = useSaveWorkflow();
  const setStatus = useSetWorkflowStatus();
  const navigate = useNavigate();
  const flow = useReactFlow();
  const local = isLocal(initial, hospitals);
  const readOnlyFrom = local ? undefined : hospitalName(hospitals, initial.definedBy);

  const patch = (p: Partial<Workflow>) => {
    if (!local) return;
    setWf((w) => ({ ...w, ...p }));
    setDirty(true);
  };

  const [nodes, setNodes] = useState<Node<FlowData>[]>(() =>
    initial.nodes.map((n) => ({ id: n.id, type: "card", position: { x: n.x, y: n.y }, data: { kind: n.kind, wf: initial }, selected: n.id === "danger" })),
  );
  useEffect(() => setNodes((ns) => ns.map((n) => ({ ...n, data: { ...n.data, wf }, selected: n.id === selected }))), [wf, selected]);

  const edges: Edge[] = useMemo(
    () =>
      EDGES.filter(([a, b]) => nodes.some((n) => n.id === a) && nodes.some((n) => n.id === b)).map(([a, b]) => {
        const isOn = selected === a || selected === b;
        return { id: `${a}-${b}`, source: a, target: b, type: "default", animated: isOn, style: { stroke: isOn ? "var(--primary)" : "var(--faint-foreground)", strokeWidth: isOn ? 2 : 1.5 } };
      }),
    [nodes, selected],
  );

  const onNodesChange = useCallback((changes: NodeChange<Node<FlowData>>[]) => {
    setNodes((ns) => applyNodeChanges(changes, ns));
    if (changes.some((c) => c.type === "position" && !c.dragging)) setDirty(true);
  }, []);

  const persist = (publish: boolean) => {
    if (!local || save.isPending) return;
    const positions: FlowNode[] = nodes.map((n) => ({ id: n.id, kind: n.data.kind, x: Math.round(n.position.x), y: Math.round(n.position.y) }));
    save.mutate(
      { wf: { ...wf, nodes: positions }, publish },
      {
        onSuccess: () => {
          setDirty(false);
          if (publish) navigate({ to: "/workflows" });
        },
      },
    );
  };

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        persist(false);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  const addBlock = (kind: FlowKind) => {
    const existing = nodes.find((n) => n.data.kind === kind);
    if (existing) {
      setSelected(existing.id);
      flow.fitView({ nodes: [{ id: existing.id }], duration: 500, maxZoom: 1.1 });
      return;
    }
    if (!local) return;
    const c = flow.screenToFlowPosition({ x: window.innerWidth / 2, y: window.innerHeight / 2 });
    const node: Node<FlowData> = { id: `${kind}-${Date.now()}`, type: "card", position: c, data: { kind, wf } };
    setNodes((ns) => [...ns, node]);
    setSelected(node.id);
    setDirty(true);
    toast(t("workflows.builder.blockAdded", { block: t(NODE_META[kind].title) }));
  };

  const selectedKind = nodes.find((n) => n.id === selected)?.data.kind;
  const statusChip = wf.status === "active" ? t("workflows.builder.live") : wf.status === "draft" ? t("workflows.builder.draft") : t("workflows.builder.archived");
  const saveLine = save.isPending ? t("workflows.builder.saving") : isDirty ? t("workflows.builder.unsaved") : t("workflows.builder.saved", { ago: ago(wf.updatedAt) });

  return (
    <>
      <PageHeader title={wf.title} />
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <nav aria-label={t("workflows.builder.breadcrumb")} className="flex flex-wrap items-center gap-2 text-body">
            <Link to="/workflows" className="text-muted-foreground hover:text-foreground">{t("nav.workflows")}</Link>
            <CaretRightIcon size={14} className="text-faint-foreground rtl:rotate-180" />
            <span className="text-body-strong">{wf.title}</span>
            <Chip tone={wf.status === "active" ? "green" : "neutral"}>{statusChip}</Chip>
            <span className="text-meta text-faint-foreground">{readOnlyFrom ? t("workflows.builder.from", { hospital: readOnlyFrom }) : saveLine}</span>
          </nav>
          {local ? (
            <div className="flex items-center gap-2">
              {wf.status === "active" && !isDirty ? (
                <Button variant="ghost" icon={ArchiveIcon} isDisabled={setStatus.isPending} onPress={() => setStatus.mutate({ id: wf.id, status: "archived" }, { onSuccess: () => navigate({ to: "/workflows" }) })}>
                  {t("workflows.builder.archive")}
                </Button>
              ) : null}
              {wf.status === "active" && !isDirty ? (
                <Link to="/workflows" search={{ run: wf.id }}><Button icon={PlayIcon}>{t("workflows.run")}</Button></Link>
              ) : null}
              {isDirty ? <Button onPress={() => persist(false)} isDisabled={save.isPending}>{t("workflows.builder.save")}</Button> : null}
              <Button variant="primary" icon={BroadcastIcon} onPress={() => persist(true)} isDisabled={save.isPending}>{t("workflows.builder.publish")}</Button>
            </div>
          ) : (
            <Tooltip content={t("workflows.readOnly", { hospital: readOnlyFrom ?? "" })}>
              <Button variant="primary" icon={BroadcastIcon} isDisabled>{t("workflows.builder.publish")}</Button>
            </Tooltip>
          )}
        </div>

        <div className="relative h-[calc(100dvh-190px)] min-h-[560px] overflow-hidden rounded-card border border-border bg-muted">
          <ReactFlow
            nodes={nodes}
            edges={edges}
            nodeTypes={nodeTypes}
            onNodesChange={onNodesChange}
            onNodeClick={(_, n) => setSelected(n.id)}
            onPaneClick={() => setSelected(null)}
            nodesDraggable={local}
            panOnDrag={isPan ? true : [1, 2]}
            selectionOnDrag={!isPan}
            fitView
            fitViewOptions={{ padding: { top: "48px", left: "96px", bottom: "90px", right: "340px" }, maxZoom: 1 }}
            proOptions={{ hideAttribution: true }}
            minZoom={0.3}
            maxZoom={1.6}
            className={cx("[&_.react-flow__edge-path]:transition-[stroke]", isPan && "cursor-grab")}
          >
            <Background variant={BackgroundVariant.Dots} gap={24} size={2} color="var(--input)" />
            <MiniMap
              className="!m-4 !rounded-[14px] glass-strong !bg-transparent"
              style={{ right: selected ? 316 : 0, width: 176, height: 108 }}
              nodeColor={(n) => (n.id === selected ? "var(--primary)" : "var(--input)")}
              nodeBorderRadius={4}
              maskColor="transparent"
              pannable
              zoomable
            />
          </ReactFlow>

          <div className="glass glass-specular absolute left-4 top-4 z-10 flex flex-col gap-0.5 rounded-[22px] p-1.5" role="toolbar" aria-label={t("workflows.builder.blocks")}>
            {FLOW_KINDS.map((k) => {
              const I = NODE_META[k].icon;
              const isOn = selectedKind === k;
              const title = t(NODE_META[k].title);
              return (
                <Tooltip key={k} placement="right" content={t(local ? "workflows.builder.addOrFind" : "workflows.builder.find", { block: title })}>
                  <AriaButton
                    aria-label={title}
                    onPress={() => addBlock(k)}
                    className={cx("flex size-9 items-center justify-center rounded-full outline-none data-[hovered]:bg-foreground/5 data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring", isOn && "bg-primary text-primary-foreground data-[hovered]:bg-primary")}
                  >
                    <I size={18} />
                  </AriaButton>
                </Tooltip>
              );
            })}
          </div>

          <div className="glass glass-specular absolute bottom-4 left-4 z-10 flex flex-col rounded-[20px] p-1" role="toolbar" aria-label={t("workflows.builder.zoom")}>
            <ToolButton icon={PlusIcon} label={t("workflows.builder.zoomIn")} onPress={() => flow.zoomIn({ duration: 200 })} />
            <ToolButton icon={MinusIcon} label={t("workflows.builder.zoomOut")} onPress={() => flow.zoomOut({ duration: 200 })} />
            <ToolButton icon={ArrowsOutSimpleIcon} label={t("workflows.builder.fit")} onPress={() => flow.fitView({ duration: 400, padding: 0.18 })} />
          </div>

          <div className="glass glass-specular absolute bottom-4 left-1/2 z-10 flex -translate-x-1/2 items-center gap-1 rounded-full p-1.5" role="toolbar" aria-label={t("workflows.builder.tools")}>
            {([[CursorIcon, "workflows.builder.select", false], [HandIcon, "workflows.builder.pan", true]] as const).map(([I, l, v]) => (
              <Tooltip key={l} content={t(l)}>
                <AriaButton
                  aria-label={t(l)}
                  aria-pressed={isPan === v}
                  onPress={() => setPan(v)}
                  className={cx("flex size-8 items-center justify-center rounded-full outline-none data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring", isPan === v ? "bg-foreground text-background" : "data-[hovered]:bg-foreground/5")}
                >
                  <I size={16} />
                </AriaButton>
              </Tooltip>
            ))}
            <span className="mx-1 h-5 w-px bg-border" />
            <span className="px-2 text-chip text-muted-foreground">{t("workflows.builder.counts", { blocks: nodes.length, links: edges.length })}</span>
          </div>

          {selectedKind ? <Inspector kind={selectedKind} wf={wf} hospitals={hospitals} readOnlyFrom={readOnlyFrom} onChange={patch} onClose={() => setSelected(null)} /> : null}
        </div>
      </div>
    </>
  );
}

function ToolButton({ icon: I, label, onPress }: { icon: Icon; label: string; onPress: () => void }) {
  return (
    <AriaButton aria-label={label} onPress={onPress} className="flex size-8 items-center justify-center rounded-full outline-none data-[hovered]:bg-foreground/5 data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring">
      <I size={16} />
    </AriaButton>
  );
}
