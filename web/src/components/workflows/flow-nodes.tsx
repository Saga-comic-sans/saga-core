import { Handle, Position, type NodeProps } from "@xyflow/react";
import { BellIcon, BroadcastIcon, GearSixIcon, CheckCircleIcon, CheckIcon, DotsThreeIcon, LightningIcon, ListBulletsIcon, PackageIcon, TreeStructureIcon, UserCheckIcon, WarningOctagonIcon, XIcon, type Icon } from "@phosphor-icons/react";
import { Chip } from "@/components/ui/badges";
import { DANGER, RESOURCE_KIND_ICON, targetsLabel } from "@/lib/workflows";
import { cx } from "@/lib/cx";
import type { FlowNode, Workflow } from "@/features/workflows";
import { TYPE_ICON } from "@/shared/lib/field-type-icon";

export const NODE_META: Record<FlowNode["kind"], { label: string; title: string; icon: Icon }> = {
  trigger: { label: "Trigger", title: "Manual launch", icon: LightningIcon },
  executors: { label: "Executors", title: "Who can execute", icon: UserCheckIcon },
  data: { label: "Data", title: "Required data", icon: ListBulletsIcon },
  resource: { label: "Resource", title: "Resource", icon: PackageIcon },
  targets: { label: "Targets", title: "Send to", icon: BroadcastIcon },
  danger: { label: "Danger", title: "Danger level", icon: WarningOctagonIcon },
  approval: { label: "Approval", title: "Approval", icon: CheckCircleIcon },
  notify: { label: "Notify", title: "Notify", icon: BellIcon },
  response: { label: "On response", title: "Answer", icon: TreeStructureIcon },
  action: { label: "Steps", title: "Change data", icon: GearSixIcon },
};

export type FlowData = { kind: FlowNode["kind"]; wf: Workflow };

const handle = "!size-2.5 !border-[1.5px] !border-faint-foreground !bg-card";

export function FlowCard({ data, selected }: NodeProps & { data: FlowData }) {
  const { kind, wf } = data;
  const m = NODE_META[kind];
  const I = m.icon;
  const vertical = kind === "response";
  return (
    <div className={cx("w-[224px] rounded-panel border bg-card shadow-field transition-[border-color,box-shadow]", selected ? "border-primary ring-1 ring-primary" : "border-border")}>
      {kind !== "trigger" && kind !== "executors" && <Handle type="target" position={vertical ? Position.Top : Position.Left} className={cx(handle, selected && "!border-primary")} />}
      <div className="flex items-center gap-2 border-b border-separator px-3 py-2.5">
        <span className={cx("flex size-6 items-center justify-center rounded-control", selected ? "bg-primary text-primary-foreground" : "bg-subtle")}><I size={14} /></span>
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="text-[9px] font-medium uppercase leading-3 tracking-[0.06em] text-faint-foreground">{m.label}</span>
          <span className="truncate text-body-strong">{m.title}</span>
        </span>
        <DotsThreeIcon size={16} className="text-faint-foreground" />
      </div>
      <div className="flex flex-col gap-2 px-3 pb-3 pt-2.5 text-meta text-muted-foreground">
        <Body kind={kind} wf={wf} />
      </div>
      {kind !== "response" && <Handle type="source" position={kind === "danger" ? Position.Bottom : Position.Right} className={cx(handle, selected && "!border-primary")} />}
    </div>
  );
}

function Body({ kind, wf }: FlowData) {
  switch (kind) {
    case "trigger":
      return <p>Started by an executor from Workflows, a patient record or ⌘K.</p>;
    case "executors":
      return (
        <>
          <div className="flex flex-wrap gap-1.5">{wf.roles.map((r) => <Chip key={r} tone="neutral">{r}</Chip>)}</div>
          <p>Any department · this hospital</p>
        </>
      );
    case "data":
      return (
        <ul className="flex flex-col gap-1.5">
          {wf.fields.map((f) => {
            const FI = TYPE_ICON[f.type === "select" ? "select" : f.type === "number" ? "number" : f.type === "date" ? "date" : "text"];
            return (
              <li key={f.id} className="flex items-center gap-2 text-body text-foreground">
                <FI size={14} className="text-muted-foreground" />
                <span className="flex-1 truncate">{f.label}</span>
                <span className="text-meta text-faint-foreground">{f.type}{f.required ? " · req." : ""}</span>
              </li>
            );
          })}
        </ul>
      );
    case "resource": {
      const RI = RESOURCE_KIND_ICON[wf.resourceType];
      return (
        <>
          <span className="flex items-center gap-2 text-body-strong text-foreground"><RI size={15} />{wf.resource}</span>
          <p>Quantity from the request · reserved on accept</p>
        </>
      );
    }
    case "targets":
      return (
        <>
          <div className="flex rounded-[7px] bg-subtle p-0.5 text-chip">
            {["Chosen", "All", "Nearest"].map((l) => (
              <span key={l} className={cx("flex-1 rounded-[5px] py-1 text-center", (l === "All" ? wf.targets === "all" : l === "Chosen" ? wf.targets !== "all" : false) && "bg-card text-foreground shadow-field")}>{l}</span>
            ))}
          </div>
          <p>{wf.scope === "internal" ? "This hospital only" : `${targetsLabel(wf)}${wf.scope === "both" ? " + this hospital" : ""}`} · first {wf.maxResponders} to accept respond</p>
        </>
      );
    case "danger":
      return (
        <>
          <div className="grid grid-cols-4 gap-1">
            {(["low", "medium", "high", "critical"] as const).map((d) => (
              <span key={d} className={cx("rounded-[5px] py-1 text-center text-chip", wf.danger === d ? (d === "critical" ? "bg-alert-soft text-alert ring-1 ring-alert" : "bg-foreground text-background") : "bg-subtle")}>
                {d === "medium" ? "Med" : DANGER[d].label}
              </span>
            ))}
          </div>
          <p>{DANGER[wf.danger].answer}</p>
        </>
      );
    case "response":
      return (
        <ul className="flex flex-col gap-1.5">
          <li className="flex items-start gap-2"><CheckIcon size={13} weight="bold" className="mt-0.5 text-primary" />Accepted → reserve, notify the requester</li>
          <li className="flex items-start gap-2"><XIcon size={13} className="mt-0.5" />Declined → ask the next hospital</li>
        </ul>
      );
    case "action":
      return wf.actions.length ? (
        <ul className="flex flex-col gap-1.5">
          {wf.actions.map((a) => (
            <li key={a.id} className="flex items-start gap-2"><GearSixIcon size={13} className="mt-0.5" /><span className="truncate">On {a.on} · {a.kind}{a.op ? ` ${a.op}` : ""} {a.resource ?? a.table ?? a.role ?? ""}</span></li>
          ))}
        </ul>
      ) : <p>No step yet: add one in the panel.</p>;
    default:
      return <p>Configure in the panel.</p>;
  }
}
