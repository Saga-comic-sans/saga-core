import { useState, type ReactNode } from "react";
import { CheckIcon, LockSimpleIcon, PlusIcon, TrashIcon, XIcon } from "@phosphor-icons/react";
import { Button, IconButton } from "@/components/ui/button";
import { Checkbox, FieldRow, Select, Switch, TextField } from "@/components/ui/fields";
import { SegmentedControl } from "@/components/ui/tabs";
import { cx } from "@/lib/cx";
import { useT, type MessageKey } from "@/i18n";
import { DANGER, DANGERS, NODE_META, RESOURCE_KIND, RESOURCE_KINDS } from "../lib/workflows";
import type { FlowKind, Hospital, ResourceKind, Workflow, WorkflowField } from "../types";

type Patch = (p: Partial<Workflow>) => void;

const FIELD_TYPES = ["text", "number", "select", "date"] as const satisfies readonly WorkflowField["type"][];
const ESCALATE_TO: { id: string; label: MessageKey }[] = [
  { id: "Network coordinator", label: "workflows.escalate.coordinator" },
  { id: "Director of the hospital", label: "workflows.escalate.director" },
  { id: "Regional health office", label: "workflows.escalate.regional" },
];

function Label({ children }: { children: ReactNode }) {
  return <h4 className="text-label text-faint-foreground">{children}</h4>;
}

interface InspectorProps {
  kind: FlowKind;
  wf: Workflow;
  hospitals: Hospital[];
  /** A definition received from another hospital: shown, not changed. */
  readOnlyFrom?: string;
  onChange: Patch;
  onClose: () => void;
}

export function Inspector({ kind, wf, hospitals, readOnlyFrom, onChange, onClose }: InspectorProps) {
  const t = useT();
  const title = t(NODE_META[kind].title);
  return (
    <aside className="glass-strong glass-specular absolute bottom-4 end-4 top-4 z-10 flex w-[300px] flex-col rounded-card animate-fade-up" aria-label={t("workflows.inspector.label", { block: title })}>
      <div className="flex items-start justify-between px-5 pb-3 pt-5">
        <div className="flex flex-col">
          <span className="text-section">{title}</span>
          <span className="text-meta text-faint-foreground">{t("workflows.inspector.settings")}</span>
        </div>
        <IconButton icon={XIcon} aria-label={t("workflows.inspector.close")} size="sm" onPress={onClose} />
      </div>
      {readOnlyFrom ? (
        <p className="mx-5 mb-3 flex items-center gap-2 rounded-[10px] bg-muted px-3 py-2 text-meta text-muted-foreground">
          <LockSimpleIcon size={14} /> {t("workflows.readOnly", { hospital: readOnlyFrom })}
        </p>
      ) : null}
      <div className="flex flex-1 flex-col gap-5 overflow-y-auto px-5 pb-5" inert={!!readOnlyFrom}>
        {kind === "trigger" ? (
          <>
            <TextField label={t("workflows.inspector.name")} value={wf.title} onChange={(title) => onChange({ title })} />
            <TextField label={t("workflows.inspector.when")} multiline value={wf.description} onChange={(description) => onChange({ description })} />
          </>
        ) : null}
        {kind === "executors" ? <Roles wf={wf} onChange={onChange} /> : null}
        {kind === "data" ? <Fields wf={wf} onChange={onChange} /> : null}
        {kind === "resource" ? (
          <>
            <Select
              label={t("workflows.inspector.resourceType")}
              selectedKey={wf.resourceType}
              onSelectionChange={(k) => onChange({ resourceType: k as ResourceKind })}
              options={RESOURCE_KINDS.map((k) => ({ id: k, label: t(RESOURCE_KIND[k].label) }))}
            />
            <TextField label={t("workflows.inspector.resource")} value={wf.resource} onChange={(resource) => onChange({ resource })} />
          </>
        ) : null}
        {kind === "targets" ? <Targets wf={wf} hospitals={hospitals} onChange={onChange} /> : null}
        {kind === "danger" || kind === "response" || kind === "approval" || kind === "notify" ? <DangerSettings wf={wf} onChange={onChange} /> : null}
      </div>
    </aside>
  );
}

function Roles({ wf, onChange }: { wf: Workflow; onChange: Patch }) {
  const t = useT();
  const [role, setRole] = useState("");
  const add = () => {
    const r = role.trim();
    if (r && !wf.roles.includes(r)) onChange({ roles: [...wf.roles, r] });
    setRole("");
  };
  return (
    <>
      <Label>{t("workflows.inspector.roles")}</Label>
      <ul className="flex flex-col gap-1.5">
        {wf.roles.map((r) => (
          <li key={r} className="flex h-9 items-center justify-between rounded-control border border-border bg-card pe-1 ps-3 text-body">
            {r}
            <IconButton icon={TrashIcon} aria-label={t("workflows.inspector.remove", { name: r })} size="sm" className="size-7" onPress={() => onChange({ roles: wf.roles.filter((x) => x !== r) })} />
          </li>
        ))}
      </ul>
      <form
        className="flex gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          add();
        }}
      >
        <TextField aria-label={t("workflows.inspector.addRole")} placeholder={t("workflows.inspector.rolePlaceholder")} value={role} onChange={setRole} className="flex-1" />
        <Button type="submit" icon={PlusIcon} isDisabled={!role.trim()}>{t("workflows.inspector.add")}</Button>
      </form>
    </>
  );
}

function Fields({ wf, onChange }: { wf: Workflow; onChange: Patch }) {
  const t = useT();
  const set = (i: number, patch: Partial<WorkflowField>) => onChange({ fields: wf.fields.map((f, j) => (j === i ? { ...f, ...patch } : f)) });
  return (
    <>
      <Label>{t("workflows.inspector.fields")}</Label>
      <ul className="flex flex-col gap-2.5">
        {wf.fields.map((f, i) => (
          <li key={f.id} className="flex flex-col gap-2 rounded-panel border border-border bg-card p-2.5">
            <div className="flex items-center gap-1.5">
              <TextField aria-label={t("workflows.inspector.fieldLabel")} value={f.label} onChange={(label) => set(i, { label })} className="flex-1" />
              <IconButton icon={TrashIcon} aria-label={t("workflows.inspector.remove", { name: f.label })} size="sm" onPress={() => onChange({ fields: wf.fields.filter((_, j) => j !== i) })} />
            </div>
            <div className="flex items-center justify-between gap-2">
              <Select
                aria-label={t("workflows.inspector.fieldType")}
                className="w-32"
                selectedKey={f.type}
                onSelectionChange={(k) => set(i, { type: k as WorkflowField["type"] })}
                options={FIELD_TYPES.map((x) => ({ id: x, label: t(`workflows.fieldType.${x}`) }))}
              />
              <Checkbox isSelected={f.required} onChange={(required) => set(i, { required })}>{t("workflows.inspector.required")}</Checkbox>
            </div>
            {f.type === "select" ? (
              <TextField
                label={t("workflows.inspector.options")}
                description={t("workflows.inspector.optionsHint")}
                value={(f.options ?? []).join(", ")}
                onChange={(v) => set(i, { options: v.split(",").map((o) => o.trim()).filter(Boolean) })}
              />
            ) : null}
          </li>
        ))}
      </ul>
      <Button icon={PlusIcon} onPress={() => onChange({ fields: [...wf.fields, { id: `f${Date.now()}`, label: t("workflows.inspector.newField"), type: "text", required: false }] })}>
        {t("workflows.inspector.addField")}
      </Button>
    </>
  );
}

function Targets({ wf, hospitals, onChange }: { wf: Workflow; hospitals: Hospital[]; onChange: Patch }) {
  const t = useT();
  const others = hospitals.filter((h) => h.status !== "local");
  const chosen = wf.targets === "all" ? [] : wf.targets;
  return (
    <>
      <SegmentedControl
        aria-label={t("workflows.block.targetsTitle")}
        className="w-full"
        value={wf.targets === "all" ? "all" : "chosen"}
        onChange={(v) => onChange({ targets: v === "all" ? "all" : others.map((h) => h.id) })}
        items={[
          { id: "chosen", label: t("workflows.inspector.chosen") },
          { id: "all", label: t("workflows.targets.all") },
        ]}
      />
      {wf.targets !== "all" ? (
        <div className="flex flex-col gap-2">
          {others.map((h) => (
            <Checkbox key={h.id} isSelected={chosen.includes(h.id)} onChange={(on) => onChange({ targets: on ? [...chosen, h.id] : chosen.filter((x) => x !== h.id) })}>
              {h.name}
            </Checkbox>
          ))}
        </div>
      ) : null}
      <FieldRow
        title={t("workflows.inspector.nearest")}
        hint={t("workflows.inspector.nearestHint")}
        control={<Switch aria-label={t("workflows.inspector.nearest")} isSelected={wf.nearestFirst} onChange={(nearestFirst) => onChange({ nearestFirst })} />}
      />
      <Select
        label={t("workflows.inspector.responders")}
        selectedKey={String(wf.maxResponders)}
        onSelectionChange={(k) => onChange({ maxResponders: Number(k) })}
        options={[1, 2, 3, 5].map((n) => ({ id: String(n), label: t("workflows.card.first", { n }) }))}
      />
    </>
  );
}

function DangerSettings({ wf, onChange }: { wf: Workflow; onChange: Patch }) {
  const t = useT();
  return (
    <>
      <Label>{t("workflows.inspector.level")}</Label>
      <div className="flex flex-col gap-2" role="radiogroup" aria-label={t("workflows.dangerLevel")}>
        {DANGERS.map((d) => {
          const isOn = wf.danger === d;
          return (
            <button
              type="button"
              key={d}
              role="radio"
              aria-checked={isOn}
              onClick={() => onChange({ danger: d, responseMinutes: DANGER[d].minutes, banner: d === "critical" ? wf.banner : false })}
              className={cx(
                "flex items-center gap-2.5 rounded-panel border bg-card px-3 py-2.5 text-start outline-none focus-visible:outline-2 focus-visible:outline-ring",
                isOn ? "border-primary ring-1 ring-primary" : "border-border hover:bg-muted",
              )}
            >
              <span className={cx("size-2 rounded-full", d === "critical" ? "bg-alert" : d === "low" ? "bg-faint-foreground" : "bg-foreground")} />
              <span className="flex flex-1 flex-col">
                <span className="text-body-strong">{t(DANGER[d].label)}</span>
                <span className="text-meta text-faint-foreground">{t(DANGER[d].answer)}</span>
              </span>
              {isOn ? (
                <span className="flex size-[18px] items-center justify-center rounded-full bg-primary text-primary-foreground">
                  <CheckIcon size={11} weight="bold" />
                </span>
              ) : null}
            </button>
          );
        })}
      </div>
      <Label>{t("workflows.inspector.noAnswer")}</Label>
      <FieldRow
        title={t("workflows.inspector.escalate")}
        hint={t("workflows.inspector.escalateHint", { minutes: wf.responseMinutes })}
        control={<Switch aria-label={t("workflows.inspector.escalate")} isSelected={wf.escalate} onChange={(escalate) => onChange({ escalate })} />}
      />
      <Select
        aria-label={t("workflows.inspector.escalateTo")}
        selectedKey={wf.escalateTo}
        isDisabled={!wf.escalate}
        onSelectionChange={(k) => onChange({ escalateTo: String(k) })}
        options={ESCALATE_TO.map((x) => ({ id: x.id, label: t(x.label) }))}
      />
      <Label>{t("workflows.inspector.notify")}</Label>
      <FieldRow
        title={t("workflows.inspector.sms")}
        hint={t("workflows.inspector.smsHint")}
        control={<Switch aria-label={t("workflows.inspector.sms")} isSelected={wf.notifySms} onChange={(notifySms) => onChange({ notifySms })} />}
      />
      <FieldRow
        title={t("workflows.inspector.banner")}
        hint={t("workflows.inspector.bannerHint")}
        control={<Switch aria-label={t("workflows.inspector.banner")} isSelected={wf.banner} isDisabled={wf.danger !== "critical"} onChange={(banner) => onChange({ banner })} />}
      />
    </>
  );
}
