import { Handle, Position, type NodeProps } from "@xyflow/react";
import { CheckIcon, DotsThreeIcon, XIcon } from "@phosphor-icons/react";
import { Chip } from "@/components/ui/badges";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import { TYPE_ICON } from "@/shared/lib/field-type-icon";
import { DANGER, DANGERS, NODE_META, RESOURCE_KIND } from "../lib/workflows";
import type { FlowKind, Workflow } from "../types";

export type FlowData = { kind: FlowKind; wf: Workflow };

const handle = "!size-2.5 !border-[1.5px] !border-faint-foreground !bg-card";

export function FlowCard({ data, selected }: NodeProps & { data: FlowData }) {
  const t = useT();
  const { kind, wf } = data;
  const m = NODE_META[kind];
  const vertical = kind === "response";
  return (
    <div className={cx("w-[224px] rounded-panel border bg-card shadow-field transition-[border-color,box-shadow]", selected ? "border-primary ring-1 ring-primary" : "border-border")}>
      {kind !== "trigger" && kind !== "executors" ? <Handle type="target" position={vertical ? Position.Top : Position.Left} className={cx(handle, selected && "!border-primary")} /> : null}
      <div className="flex items-center gap-2 border-b border-separator px-3 py-2.5">
        <span className={cx("flex size-6 items-center justify-center rounded-control", selected ? "bg-primary text-primary-foreground" : "bg-subtle")}>
          <m.icon size={14} />
        </span>
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="text-[9px] font-medium uppercase leading-3 tracking-[0.06em] text-faint-foreground">{t(m.label)}</span>
          <span className="truncate text-body-strong">{t(m.title)}</span>
        </span>
        <DotsThreeIcon size={16} className="text-faint-foreground" />
      </div>
      <div className="flex flex-col gap-2 px-3 pb-3 pt-2.5 text-meta text-muted-foreground">
        <Body kind={kind} wf={wf} />
      </div>
      {kind !== "response" ? <Handle type="source" position={kind === "danger" ? Position.Bottom : Position.Right} className={cx(handle, selected && "!border-primary")} /> : null}
    </div>
  );
}

function Body({ kind, wf }: FlowData) {
  const t = useT();
  switch (kind) {
    case "trigger":
      return <p>{t("workflows.card.trigger")}</p>;
    case "executors":
      return (
        <>
          <div className="flex flex-wrap gap-1.5">{wf.roles.map((r) => <Chip key={r} tone="neutral">{r}</Chip>)}</div>
          <p>{t("workflows.card.executors")}</p>
        </>
      );
    case "data":
      return (
        <ul className="flex flex-col gap-1.5">
          {wf.fields.map((f) => {
            const FI = TYPE_ICON[f.type];
            return (
              <li key={f.id} className="flex items-center gap-2 text-body text-foreground">
                <FI size={14} className="text-muted-foreground" />
                <span className="flex-1 truncate">{f.label}</span>
                <span className="text-meta text-faint-foreground">{t(`workflows.fieldType.${f.type}`)}{f.required ? ` · ${t("workflows.card.req")}` : ""}</span>
              </li>
            );
          })}
        </ul>
      );
    case "resource": {
      const RI = RESOURCE_KIND[wf.resourceType].icon;
      return (
        <span className="flex items-center gap-2 text-body-strong text-foreground"><RI size={15} />{wf.resource}</span>
      );
    }
    case "targets":
      return (
        <>
          <div className="flex rounded-[7px] bg-subtle p-0.5 text-chip">
            {(["chosen", "all"] as const).map((l) => (
              <span key={l} className={cx("flex-1 rounded-[5px] py-1 text-center", (l === "all") === (wf.targets === "all") && "bg-card text-foreground shadow-field")}>
                {t(l === "all" ? "workflows.card.all" : "workflows.card.chosen")}
              </span>
            ))}
          </div>
          <p>
            {wf.targets === "all" ? t("workflows.targets.all") : t("workflows.targets.n", { n: wf.targets.length })} · {t("workflows.card.first", { n: wf.maxResponders })}
          </p>
        </>
      );
    case "danger":
      return (
        <>
          <div className="grid grid-cols-4 gap-1">
            {DANGERS.map((d) => (
              <span key={d} className={cx("truncate rounded-[5px] px-0.5 py-1 text-center text-chip", wf.danger === d ? (d === "critical" ? "bg-alert-soft text-alert ring-1 ring-alert" : "bg-foreground text-background") : "bg-subtle")}>
                {t(DANGER[d].label)}
              </span>
            ))}
          </div>
          <p>{t(DANGER[wf.danger].answer)}</p>
        </>
      );
    case "response":
      return (
        <ul className="flex flex-col gap-1.5">
          <li className="flex items-start gap-2"><CheckIcon size={13} weight="bold" className="mt-0.5 text-primary" />{t("workflows.card.accepted")}</li>
          <li className="flex items-start gap-2"><XIcon size={13} className="mt-0.5" />{t("workflows.card.declined")}</li>
        </ul>
      );
    case "approval":
    case "notify":
      return <p>{t("workflows.card.configure")}</p>;
    default: {
      const never: never = kind;
      return never;
    }
  }
}
