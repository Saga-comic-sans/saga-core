import { PlusIcon, TrashIcon } from "@phosphor-icons/react";
import { Button, IconButton } from "@/components/ui/button";
import { Select, TextField } from "@/components/ui/fields";
import type { Workflow, WorkflowAction } from "../types";

type Kind = WorkflowAction["kind"];
type On = WorkflowAction["on"];

const ON: { id: On; label: string }[] = [
  { id: "launch", label: "On launch (here)" },
  { id: "accept", label: "On accept (where accepted)" },
  { id: "fulfil", label: "On fulfil (here)" },
];
const KINDS: { id: Kind; label: string }[] = [
  { id: "resource", label: "Resource" },
  { id: "patient", label: "Patient" },
  { id: "notify", label: "Notify" },
  { id: "row", label: "Table row" },
];
const OPS: Partial<Record<Kind, { id: string; label: string }[]>> = {
  resource: [
    { id: "status", label: "Set status" },
    { id: "decrease", label: "Take from stock" },
    { id: "increase", label: "Add to stock" },
    { id: "lend", label: "Lend to requester" },
  ],
  patient: [
    { id: "status", label: "Set status" },
    { id: "ward", label: "Set ward" },
    { id: "bed", label: "Set bed" },
    { id: "attending", label: "Set attending" },
    { id: "custom", label: "Set custom column" },
  ],
};

const blank = (n: number): WorkflowAction => ({ id: `step-${n}`, on: "accept", kind: "resource", op: "decrease", resource: "", value: "{{units}}" });

/** Steps that change this hospital's data when a run is launched, accepted or fulfilled. */
export function StepsEditor({ wf, onChange }: { wf: Workflow; onChange: (p: Partial<Workflow>) => void }) {
  const steps = wf.actions;
  const set = (i: number, p: Partial<WorkflowAction>) => onChange({ actions: steps.map((s, j) => (j === i ? { ...s, ...p } : s)) });
  const fieldIds = wf.fields.map((f) => `{{${f.id}}}`).join(" ");
  return (
    <div className="flex flex-col gap-4">
      <p className="text-meta text-muted-foreground">
        Steps run through the hospital's own rules and audit log, in the same transaction as the launch, answer or fulfil: if one fails, nothing is saved.
        Use run fields as {fieldIds || "{{field}}"}.
      </p>
      {steps.map((s, i) => (
        <div key={s.id} className="flex flex-col gap-2.5 rounded-panel border border-border p-3">
          <div className="flex items-center gap-2">
            <span className="text-body-strong">Step {i + 1}</span>
            <IconButton icon={TrashIcon} size="sm" aria-label={`Remove step ${i + 1}`} className="ml-auto" onPress={() => onChange({ actions: steps.filter((_, j) => j !== i) })} />
          </div>
          <div className="grid grid-cols-2 gap-2">
            <Select aria-label="When" selectedKey={s.on} onSelectionChange={(k) => set(i, { on: String(k) as On })} options={ON} />
            <Select aria-label="Kind" selectedKey={s.kind} onSelectionChange={(k) => set(i, { kind: String(k) as Kind, op: OPS[String(k) as Kind]?.[0].id })} options={KINDS} />
          </div>
          {OPS[s.kind] && <Select aria-label="Operation" selectedKey={s.op ?? null} onSelectionChange={(k) => set(i, { op: String(k) })} options={OPS[s.kind]!} />}
          {s.kind === "resource" && <TextField label="Resource code" value={s.resource ?? ""} onChange={(resource) => set(i, { resource })} placeholder="BLO-0042" />}
          {s.kind === "patient" && <TextField label="Patient MRN" value={s.patient ?? ""} onChange={(patient) => set(i, { patient })} placeholder="{{mrn}} (default)" />}
          {(s.kind === "row" || (s.kind === "patient" && s.op === "custom")) && <TextField label={s.kind === "row" ? "Column" : "Custom column key"} value={s.field ?? ""} onChange={(field) => set(i, { field })} />}
          {s.kind === "row" && (
            <>
              <TextField label="Table" value={s.table ?? ""} onChange={(table) => set(i, { table })} placeholder="resources, patients, loans, vitals…" />
              <TextField label="Row id" value={s.row ?? ""} onChange={(row) => set(i, { row })} placeholder="fixed row id (uuid); administrators only" />
            </>
          )}
          {s.kind === "notify" ? (
            <>
              <TextField label="Role told (empty: the launcher)" value={s.role ?? ""} onChange={(role) => set(i, { role })} placeholder="Head nurse" />
              <TextField label="Message" value={s.message ?? ""} onChange={(message) => set(i, { message })} placeholder="{{mrn}} arrives in ICU" />
            </>
          ) : (
            <TextField label={s.kind === "resource" && s.op !== "status" ? "Quantity" : "Value"} value={s.value ?? ""} onChange={(value) => set(i, { value })} />
          )}
        </div>
      ))}
      <Button icon={PlusIcon} onPress={() => onChange({ actions: [...steps, blank(Date.now())] })}>Add step</Button>
    </div>
  );
}
