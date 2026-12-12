import { useCallback, useEffect, useMemo, useState } from "react";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { Background, BackgroundVariant, MiniMap, ReactFlow, ReactFlowProvider, useReactFlow, type Edge, type Node, type NodeChange, applyNodeChanges } from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { Button as AriaButton } from "react-aria-components";
import { toast } from "sonner";
import { ArrowsOutSimpleIcon, BroadcastIcon, CaretRightIcon, ClockCounterClockwiseIcon, CursorIcon, HandIcon, MinusIcon, PlayIcon, PlusIcon } from "@phosphor-icons/react";
import { PageHeader } from "@/components/shell/page-header";
import { Button } from "@/components/ui/button";
import { Chip } from "@/components/ui/badges";
import { Tooltip } from "@/components/ui/overlays";
import { ErrorState } from "@/components/ui/feedback";
import { PageLoader } from "@/components/brand/loader";
import { FlowCard, NODE_META, type FlowData } from "@/components/workflows/flow-nodes";
import { Inspector } from "@/components/workflows/inspector";
import { useNetworkHospitals, useSaveWorkflow, useWorkflow } from "@/features/workflows";
import { useNodeIdentity } from "@/features/health";
import { ago } from "@/lib/format";
import { cx } from "@/lib/cx";
import type { FlowNode, NetworkHospital, Workflow } from "@/features/workflows";

export const Route = createFileRoute("/_app/workflows/$id")({ component: BuilderPage });

const EDGES: [string, string][] = [["trigger", "data"], ["executors", "data"], ["data", "resource"], ["data", "targets"], ["resource", "danger"], ["targets", "danger"], ["danger", "response"], ["response", "action"]];
const nodeTypes = { card: FlowCard };

function BuilderPage() {
  const { id } = Route.useParams();
  const { data, isLoading, isError, refetch } = useWorkflow(id);
  if (isError) return (<><PageHeader title="Workflow" /><ErrorState onRetry={() => refetch()} /></>);
  if (isLoading || !data) return (<><PageHeader title="Workflow" /><PageLoader label="Opening the builder" /></>);
  return (
    <ReactFlowProvider>
      <Builder key={data.id} initial={data} />
    </ReactFlowProvider>
  );
}

function Builder({ initial }: { initial: Workflow }) {
  const [wf, setWf] = useState(initial);
  const [dirty, setDirty] = useState(false);
  const [savedAt, setSavedAt] = useState(initial.updatedAt);
  const [selected, setSelected] = useState<string | null>("danger");
  const [pan, setPan] = useState(false);
  const save = useSaveWorkflow();
  const { node } = useNodeIdentity();
  const { data: hospitals = [] } = useNetworkHospitals();
  const navigate = useNavigate();
  const flow = useReactFlow();

  const patch = (p: Partial<Workflow>) => {
    setWf((w) => ({ ...w, ...p }));
    setDirty(true);
  };

  const [nodes, setNodes] = useState<Node<FlowData>[]>(() => {
    const placed = initial.actions.length && !initial.nodes.some((n) => n.kind === "action") ? [...initial.nodes, { id: "action", kind: "action" as const, x: 1200, y: 380 }] : initial.nodes;
    return placed.map((n) => ({ id: n.id, type: "card", position: { x: n.x, y: n.y }, data: { kind: n.kind, wf: initial }, selected: n.id === "danger" }));
  });
  useEffect(() => setNodes((ns) => ns.map((n) => ({ ...n, data: { ...n.data, wf }, selected: n.id === selected }))), [wf, selected]);

  const edges: Edge[] = useMemo(
    () =>
      EDGES.filter(([a, b]) => nodes.some((n) => n.id === a) && nodes.some((n) => n.id === b)).map(([a, b]) => {
        const on = selected === a || selected === b;
        return { id: `${a}-${b}`, source: a, target: b, type: "default", animated: on, style: { stroke: on ? "var(--primary)" : "var(--faint-foreground)", strokeWidth: on ? 2 : 1.5 } };
      }),
    [nodes, selected],
  );

  const onNodesChange = useCallback((changes: NodeChange<Node<FlowData>>[]) => {
    setNodes((ns) => applyNodeChanges(changes, ns));
    if (changes.some((c) => c.type === "position" && !c.dragging)) setDirty(true);
  }, []);

  const persist = (publish = false) => {
    if (!wf.own) return;
    const positions: FlowNode[] = nodes.map((n) => ({ id: n.id, kind: n.data.kind, x: Math.round(n.position.x), y: Math.round(n.position.y) }));
    save.mutate(
      { wf: { ...wf, nodes: positions }, publish },
      {
        onSuccess: (w) => {
          setWf(w);
          setDirty(false);
          setSavedAt(w.updatedAt);
          if (publish) navigate({ to: "/workflows" });
        },
      },
    );
  };

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        persist();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  const addBlock = (kind: FlowNode["kind"]) => {
    const existing = nodes.find((n) => n.data.kind === kind);
    if (existing) {
      setSelected(existing.id);
      flow.fitView({ nodes: [{ id: existing.id }], duration: 500, maxZoom: 1.1 });
      return;
    }
    const c = flow.screenToFlowPosition({ x: window.innerWidth / 2, y: window.innerHeight / 2 });
    const node: Node<FlowData> = { id: `${kind}-${Date.now()}`, type: "card", position: c, data: { kind, wf } };
    setNodes((ns) => [...ns, node]);
    setSelected(node.id);
    setDirty(true);
    toast(`${NODE_META[kind].title} block added`, { description: "Connect it from the inspector." });
  };

  const selectedKind = nodes.find((n) => n.id === selected)?.data.kind;

  return (
    <>
      <PageHeader title={wf.title} />
      <div className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <nav aria-label="Breadcrumb" className="flex flex-wrap items-center gap-2 text-body">
            <Link to="/workflows" className="text-muted-foreground hover:text-foreground">Workflows</Link>
            <CaretRightIcon size={14} className="text-faint-foreground" />
            <span className="text-body-strong">{wf.title}</span>
            <Chip tone={wf.status === "active" ? "green" : "neutral"}>{wf.status === "active" ? `Live · v${wf.version}` : `Draft · v${wf.version + 1}`}</Chip>
            <span className="text-meta text-faint-foreground">{save.isPending ? `Saving on ${node}…` : dirty ? "Unsaved changes · ⌘S to save" : `Saved on ${node} · ${ago(savedAt)}`}</span>
          </nav>
          <div className="flex items-center gap-2">
            <Button variant="ghost" icon={ClockCounterClockwiseIcon} onPress={() => toast(`${wf.code} history`, { description: wf.version ? `Live version v${wf.version}, last published or saved by ${wf.definedBy} ${ago(wf.updatedAt)}. ${wf.runs} run${wf.runs === 1 ? "" : "s"} so far.` : `Draft, never published. Last saved by ${wf.definedBy} ${ago(wf.updatedAt)}.` })}>History</Button>
            <Button icon={PlayIcon} onPress={() => { const d = dryRun(wf, hospitals); (d.ok ? toast.success : toast.error)(d.ok ? "Dry run: nothing was sent" : "This workflow cannot run yet", { description: d.lines.join(" · ") }); }}>Test run</Button>
            {!wf.own && <span className="text-meta text-faint-foreground">Published by another hospital · read-only</span>}
            {wf.own && dirty && <Button onPress={() => persist()} isDisabled={save.isPending}>Save draft</Button>}
            {wf.own && <Button variant="primary" icon={BroadcastIcon} onPress={() => persist(true)} isDisabled={save.isPending}>Publish to network</Button>}
          </div>
        </div>

        <div className="relative h-[calc(100dvh-190px)] min-h-[560px] overflow-hidden rounded-card border border-border bg-muted">
          <ReactFlow
            nodes={nodes}
            edges={edges}
            nodeTypes={nodeTypes}
            onNodesChange={onNodesChange}
            onNodeClick={(_, n) => setSelected(n.id)}
            onPaneClick={() => setSelected(null)}
            panOnDrag={pan ? true : [1, 2]}
            selectionOnDrag={!pan}
            fitView
            fitViewOptions={{ padding: { top: "48px", left: "96px", bottom: "90px", right: "340px" }, maxZoom: 1 }}
            proOptions={{ hideAttribution: true }}
            minZoom={0.3}
            maxZoom={1.6}
            className={cx("[&_.react-flow__edge-path]:transition-[stroke]", pan && "cursor-grab")}
          >
            <Background variant={BackgroundVariant.Dots} gap={24} size={2} color="var(--input)" />
            <MiniMap className="!m-4 !rounded-[14px] glass-strong !bg-transparent" style={{ right: selected ? 316 : 0, width: 176, height: 108 }} nodeColor={(n) => (n.id === selected ? "var(--primary)" : "var(--input)")} nodeBorderRadius={4} maskColor="transparent" pannable zoomable />
          </ReactFlow>

          <div className="glass glass-specular absolute left-4 top-4 z-10 flex flex-col gap-0.5 rounded-[22px] p-1.5" role="toolbar" aria-label="Blocks">
            {(["trigger", "executors", "data", "resource", "targets", "danger", "approval", "notify", "response", "action"] as const).map((k) => {
              const I = NODE_META[k].icon;
              const on = selectedKind === k;
              return (
                <Tooltip key={k} placement="right" content={`${NODE_META[k].title} · click to add or find`}>
                  <AriaButton aria-label={NODE_META[k].title} onPress={() => addBlock(k)} className={cx("flex size-9 items-center justify-center rounded-full outline-none data-[hovered]:bg-foreground/5 data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring", on && "bg-primary text-primary-foreground data-[hovered]:bg-primary")}>
                    <I size={18} />
                  </AriaButton>
                </Tooltip>
              );
            })}
          </div>

          <div className="glass glass-specular absolute bottom-4 left-4 z-10 flex flex-col rounded-[20px] p-1" role="toolbar" aria-label="Zoom">
            {[[PlusIcon, "Zoom in", () => flow.zoomIn({ duration: 200 })], [MinusIcon, "Zoom out", () => flow.zoomOut({ duration: 200 })], [ArrowsOutSimpleIcon, "Fit view", () => flow.fitView({ duration: 400, padding: 0.18 })]].map(([I, l, f]) => {
              const Ic = I as typeof PlusIcon;
              return <AriaButton key={l as string} aria-label={l as string} onPress={f as () => void} className="flex size-8 items-center justify-center rounded-full outline-none data-[hovered]:bg-foreground/5 data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring"><Ic size={16} /></AriaButton>;
            })}
          </div>

          <div className="glass glass-specular absolute bottom-4 left-1/2 z-10 flex -translate-x-1/2 items-center gap-1 rounded-full p-1.5" role="toolbar" aria-label="Canvas tools">
            {[[CursorIcon, "Select", false], [HandIcon, "Pan", true]].map(([I, l, v]) => {
              const Ic = I as typeof CursorIcon;
              const on = pan === v;
              return (
                <Tooltip key={l as string} content={l as string}>
                  <AriaButton aria-label={l as string} aria-pressed={on} onPress={() => setPan(v as boolean)} className={cx("flex size-8 items-center justify-center rounded-full outline-none data-[focus-visible]:outline-2 data-[focus-visible]:outline-ring", on ? "bg-foreground text-background" : "data-[hovered]:bg-foreground/5")}>
                    <Ic size={16} />
                  </AriaButton>
                </Tooltip>
              );
            })}
            <span className="mx-1 h-5 w-px bg-border" />
            <span className="px-2 text-chip text-muted-foreground">{nodes.length} blocks · {edges.length} links</span>
          </div>

          {selectedKind && <Inspector kind={selectedKind} wf={wf} onChange={patch} onClose={() => setSelected(null)} />}
        </div>
      </div>
    </>
  );
}

/** Who a launch would ask and what it would change, from live data; sends nothing. */
function dryRun(wf: Workflow, hospitals: NetworkHospital[]): { ok: boolean; lines: string[] } {
  const lines: string[] = [];
  let ok = true;
  if (wf.scope !== "external") lines.push(`asks ${wf.roles.join(", ") || "executors"} of this hospital`);
  if (wf.scope !== "internal") {
    const peers = hospitals.filter((h) => h.status !== "local" && (wf.targets === "all" || wf.targets.includes(h.id)));
    const offline = peers.filter((h) => h.status === "offline").length;
    if (!peers.length) {
      ok = false;
      lines.push("no hospital of the network to ask");
    } else {
      const first = wf.nearestFirst && peers.length > wf.maxResponders ? `nearest ${wf.maxResponders} first, then one more per decline` : "all at once";
      lines.push(`asks ${peers.length} hospital${peers.length > 1 ? "s" : ""} (${first}${offline ? `, ${offline} offline: queued` : ""})`);
    }
  }
  const missing = wf.fields.filter((f) => !f.label.trim() || (f.type === "select" && !f.options?.length));
  if (missing.length) {
    ok = false;
    lines.push(`${missing.length} field${missing.length > 1 ? "s" : ""} incomplete`);
  }
  for (const a of wf.actions) lines.push(`on ${a.on}: ${a.kind}${a.op ? ` ${a.op}` : ""}${a.resource ? ` ${a.resource}` : a.table ? ` ${a.table}.${a.field}` : ""}`);
  lines.push(`answer within ${wf.responseMinutes} min${wf.escalate ? `, then escalate to ${wf.escalateTo}` : ""}`);
  return { ok, lines };
}
