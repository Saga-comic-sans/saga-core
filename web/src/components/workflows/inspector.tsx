import { useState } from "react";
import { CheckIcon, PlusIcon, TrashIcon, XIcon } from "@phosphor-icons/react";
import { Button, IconButton } from "@/components/ui/button";
import { Checkbox, FieldRow, Select, Switch, TextField } from "@/components/ui/fields";
import { SegmentedControl } from "@/components/ui/tabs";
import { StepsEditor, useNetworkHospitals } from "@/features/workflows";
import { DANGER, RESOURCE_KIND_LABEL } from "@/lib/workflows";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import type { Danger, FlowNode, Workflow, WorkflowField } from "@/features/workflows";
import { NODE_META } from "./flow-nodes";

const Label = ({ children }: { children: React.ReactNode }) => <h4 className="text-label text-faint-foreground">{children}</h4>;

export function Inspector({ kind, wf, onChange, onClose }: { kind: FlowNode["kind"]; wf: Workflow; onChange: (patch: Partial<Workflow>) => void; onClose: () => void }) {
  const t = useT();
  const m = NODE_META[kind];
  const resourceTypes = (Object.keys(RESOURCE_KIND_LABEL) as Workflow["resourceType"][]).map((id) => ({ id, label: t(RESOURCE_KIND_LABEL[id]) }));
  return (
    <aside className="glass-strong glass-specular absolute bottom-4 right-4 top-4 z-10 flex w-[300px] flex-col rounded-card animate-fade-up" aria-label={`${m.title} settings`}>
      <div className="flex items-start justify-between px-5 pb-3 pt-5">
        <div className="flex flex-col">
          <span className="text-section">{m.title}</span>
          <span className="text-meta text-faint-foreground">Block settings</span>
        </div>
        <IconButton icon={XIcon} aria-label="Close settings" size="sm" onPress={onClose} />
      </div>
      <div className="flex flex-1 flex-col gap-5 overflow-y-auto px-5 pb-5">
        {kind === "trigger" && (
          <>
            <TextField label="Workflow name" value={wf.title} onChange={(title) => onChange({ title })} />
            <TextField label="When to use it" multiline value={wf.description} onChange={(description) => onChange({ description })} />
          </>
        )}
        {kind === "executors" && <Roles wf={wf} onChange={onChange} />}
        {kind === "data" && <Fields wf={wf} onChange={onChange} />}
        {kind === "resource" && (
          <>
            <Select label="Resource type" selectedKey={wf.resourceType} onSelectionChange={(k) => onChange({ resourceType: k as Workflow["resourceType"] })} options={resourceTypes} />
            <TextField label="Resource" value={wf.resource} onChange={(resource) => onChange({ resource })} />
          </>
        )}
        {kind === "targets" && <Targets wf={wf} onChange={onChange} />}
        {kind === "action" && <StepsEditor wf={wf} onChange={onChange} />}
        {(kind === "danger" || kind === "response" || kind === "approval" || kind === "notify") && <DangerSettings wf={wf} onChange={onChange} />}
      </div>
    </aside>
  );
}

function Roles({ wf, onChange }: { wf: Workflow; onChange: (p: Partial<Workflow>) => void }) {
  const [role, setRole] = useState("");
  const add = () => {
    if (role.trim() && !wf.roles.includes(role.trim())) onChange({ roles: [...wf.roles, role.trim()] });
    setRole("");
  };
  return (
    <>
      <Label>Roles that can launch it</Label>
      <ul className="flex flex-col gap-1.5">
        {wf.roles.map((r) => (
          <li key={r} className="flex h-9 items-center justify-between rounded-control border border-border bg-card pl-3 pr-1 text-body">
            {r}
            <IconButton icon={TrashIcon} aria-label={`Remove ${r}`} size="sm" className="size-7" onPress={() => onChange({ roles: wf.roles.filter((x) => x !== r) })} />
          </li>
        ))}
      </ul>
      <form className="flex gap-2" onSubmit={(e) => { e.preventDefault(); add(); }}>
        <TextField aria-label="Add a role" placeholder="e.g. Head nurse" value={role} onChange={setRole} className="flex-1" />
        <Button type="submit" icon={PlusIcon} isDisabled={!role.trim()}>Add</Button>
      </form>
    </>
  );
}

function Fields({ wf, onChange }: { wf: Workflow; onChange: (p: Partial<Workflow>) => void }) {
  const set = (i: number, patch: Partial<WorkflowField>) => onChange({ fields: wf.fields.map((f, j) => (j === i ? { ...f, ...patch } : f)) });
  return (
    <>
      <Label>Data the requester must send</Label>
      <ul className="flex flex-col gap-2.5">
        {wf.fields.map((f, i) => (
          <li key={f.id} className="flex flex-col gap-2 rounded-panel border border-border bg-card p-2.5">
            <div className="flex items-center gap-1.5">
              <TextField aria-label="Field label" value={f.label} onChange={(label) => set(i, { label })} className="flex-1" />
              <IconButton icon={TrashIcon} aria-label={`Remove ${f.label}`} size="sm" onPress={() => onChange({ fields: wf.fields.filter((_, j) => j !== i) })} />
            </div>
            <div className="flex items-center justify-between gap-2">
              <Select aria-label="Field type" className="w-32" selectedKey={f.type} onSelectionChange={(k) => set(i, { type: k as WorkflowField["type"] })} options={[{ id: "text", label: "Text" }, { id: "number", label: "Number" }, { id: "select", label: "Select" }, { id: "date", label: "Date" }]} />
              <Checkbox isSelected={f.required} onChange={(required) => set(i, { required })}>Required</Checkbox>
            </div>
          </li>
        ))}
      </ul>
      <Button icon={PlusIcon} onPress={() => onChange({ fields: [...wf.fields, { id: `f-${Date.now()}`, label: "New field", type: "text", required: false }] })}>Add field</Button>
    </>
  );
}

function Targets({ wf, onChange }: { wf: Workflow; onChange: (p: Partial<Workflow>) => void }) {
  const { data: hospitals = [] } = useNetworkHospitals();
  const others = hospitals.filter((h) => h.status !== "local");
  const chosen = wf.targets === "all" ? [] : wf.targets;
  return (
    <>
      <SegmentedControl aria-label="Who answers" className="w-full" value={wf.scope} onChange={(v) => onChange({ scope: v as Workflow["scope"] })} items={[{ id: "external", label: "Other hospitals" }, { id: "internal", label: "This hospital" }, { id: "both", label: "Both" }]} />
      {wf.scope === "internal" ? (
        <p className="text-meta text-muted-foreground">Runs inside this hospital: its executors answer, nothing is sent to the network.</p>
      ) : (
      <>
      <SegmentedControl aria-label="Targets" className="w-full" value={wf.targets === "all" ? "all" : "chosen"} onChange={(v) => onChange({ targets: v === "all" ? "all" : others.slice(0, 3).map((h) => h.id) })} items={[{ id: "chosen", label: "Chosen hospitals" }, { id: "all", label: "All hospitals" }]} />
      {wf.targets !== "all" && (
        <div className="flex flex-col gap-2">
          {others.map((h) => (
            <Checkbox key={h.id} isSelected={chosen.includes(h.id)} onChange={(on) => onChange({ targets: on ? [...chosen, h.id] : chosen.filter((x) => x !== h.id) })}>
              {h.name}
            </Checkbox>
          ))}
        </div>
      )}
      <FieldRow title="Nearest first" hint="Ask the closest hospitals before the others" control={<Switch aria-label="Nearest first" isSelected={wf.nearestFirst} onChange={(nearestFirst) => onChange({ nearestFirst })} />} />
      </>
      )}
      <Select label="Responders" selectedKey={String(wf.maxResponders)} onSelectionChange={(k) => onChange({ maxResponders: Number(k) })} options={[1, 2, 3, 5].map((n) => ({ id: String(n), label: `First ${n} to accept` }))} />
    </>
  );
}

function DangerSettings({ wf, onChange }: { wf: Workflow; onChange: (p: Partial<Workflow>) => void }) {
  const minutes: Record<Danger, number> = { low: 1440, medium: 240, high: 60, critical: 10 };
  return (
    <>
      <Label>Level</Label>
      <div className="flex flex-col gap-2" role="radiogroup" aria-label="Danger level">
        {(Object.keys(DANGER) as Danger[]).map((d) => {
          const on = wf.danger === d;
          return (
            <button
              type="button"
              key={d}
              role="radio"
              aria-checked={on}
              onClick={() => onChange({ danger: d, responseMinutes: minutes[d], banner: d === "critical" ? wf.banner : false })}
              className={cx("flex items-center gap-2.5 rounded-panel border bg-card px-3 py-2.5 text-left outline-none focus-visible:outline-2 focus-visible:outline-ring", on ? "border-primary ring-1 ring-primary" : "border-border hover:bg-muted")}
            >
              <span className={cx("size-2 rounded-full", d === "critical" ? "bg-alert" : d === "low" ? "bg-faint-foreground" : "bg-foreground")} />
              <span className="flex flex-1 flex-col">
                <span className="text-body-strong">{DANGER[d].label}</span>
                <span className="text-meta text-faint-foreground">{DANGER[d].answer}</span>
              </span>
              {on && <span className="flex size-[18px] items-center justify-center rounded-full bg-primary text-primary-foreground"><CheckIcon size={11} weight="bold" /></span>}
            </button>
          );
        })}
      </div>
      <Label>If nobody answers</Label>
      <FieldRow title="Escalate" hint={`To the ${wf.escalateTo.toLowerCase()} after ${wf.responseMinutes} min`} control={<Switch aria-label="Escalate" isSelected={wf.escalate} onChange={(escalate) => onChange({ escalate })} />} />
      <Select aria-label="Escalate to" selectedKey={wf.escalateTo} isDisabled={!wf.escalate} onSelectionChange={(k) => onChange({ escalateTo: String(k) })} options={["Network coordinator", "Director of the hospital", "Regional health office"].map((x) => ({ id: x, label: x }))} />
      <Label>Notify</Label>
      <FieldRow title="SMS on-call executors" hint="At every target hospital" control={<Switch aria-label="SMS on-call executors" isSelected={wf.notifySms} onChange={(notifySms) => onChange({ notifySms })} />} />
      <FieldRow title="Banner in all hospitals" hint="Shows on every screen until answered" control={<Switch aria-label="Banner in all hospitals" isSelected={wf.banner} isDisabled={wf.danger !== "critical"} onChange={(banner) => onChange({ banner })} />} />
    </>
  );
}
