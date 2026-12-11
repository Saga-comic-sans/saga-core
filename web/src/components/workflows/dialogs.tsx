import { useMemo, useState } from "react";
import { Form } from "react-aria-components";
import { CheckIcon, ClockIcon, FlowArrowIcon, XIcon } from "@phosphor-icons/react";
import { Button } from "@/components/ui/button";
import { Chip, StatusDot } from "@/components/ui/badges";
import { Dialog } from "@/components/ui/overlays";
import { Checkbox, Select, TextField, fieldClass } from "@/components/ui/fields";
import { SegmentedControl } from "@/components/ui/tabs";
import { useExecuteWorkflow, useNetworkHospitals, useRespondRequest } from "@/features/workflows";
import { useNow } from "@/hooks/use-now";
import { DANGER } from "@/lib/workflows";
import { countdown, time } from "@/lib/format";
import { cx } from "@/lib/cx";
import type { NetworkRequest, Workflow } from "@/features/workflows";

export function ExecuteDialog({ workflow, preselect, onClose }: { workflow: Workflow; preselect?: string; onClose: () => void }) {
  const { data: hospitals = [] } = useNetworkHospitals();
  const exec = useExecuteWorkflow();
  const others = hospitals.filter((h) => h.status !== "local");
  const allowed = workflow.targets === "all" ? others : others.filter((h) => (workflow.targets as string[]).includes(h.id));
  const [mode, setMode] = useState(preselect ? "pick" : workflow.targets === "all" ? "all" : "pick");
  const [picked, setPicked] = useState<Set<string>>(new Set(preselect ? [preselect] : allowed.map((h) => h.id)));
  const [values, setValues] = useState<Record<string, string>>({});
  const d = DANGER[workflow.danger];
  const missing = workflow.fields.some((f) => f.required && !values[f.id]?.trim());
  const internalOnly = workflow.scope === "internal";
  const targets = internalOnly ? [] : mode === "all" ? allowed.map((h) => h.id) : [...picked];

  return (
    <Dialog
      isOpen
      onOpenChange={(o) => !o && onClose()}
      size="lg"
      title={<span className="flex items-center gap-2"><FlowArrowIcon size={18} />Launch · {workflow.title}</span>}
      description={workflow.description}
      footer={(close) => (
        <>
          <span className="mr-auto flex items-center gap-2 text-meta text-muted-foreground"><ClockIcon size={14} />{d.answer}</span>
          <Button variant="ghost" onPress={close}>Cancel</Button>
          <Button variant="primary" icon={FlowArrowIcon} isDisabled={missing || (!internalOnly && targets.length === 0) || exec.isPending} onPress={() => exec.mutate({ id: workflow.id, values, targets: internalOnly ? undefined : targets }, { onSuccess: close })}>
            {exec.isPending ? "Sending…" : internalOnly ? "Launch in this hospital" : `Send to ${targets.length} hospital${targets.length === 1 ? "" : "s"}${workflow.scope === "both" ? " + this hospital" : ""}`}
          </Button>
        </>
      )}
    >
      <Form className="flex flex-col gap-5" onSubmit={(e) => e.preventDefault()}>
        <div className="flex items-center gap-2">
          <StatusDot tone={d.tone}>{d.label} danger</StatusDot>
          <span className="text-faint-foreground">·</span>
          <span className="text-meta text-muted-foreground">{workflow.code} · run by {workflow.roles.join(", ")}</span>
        </div>
        <section className="flex flex-col gap-3">
          <h3 className="text-label text-faint-foreground">Required data</h3>
          <div className="grid grid-cols-2 gap-3">
            {workflow.fields.map((f) =>
              f.type === "select" ? (
                <Select key={f.id} label={`${f.label}${f.required ? "" : " (optional)"}`} placeholder="Choose…" selectedKey={values[f.id] ?? null} onSelectionChange={(k) => setValues((v) => ({ ...v, [f.id]: String(k) }))} options={(f.options ?? []).map((o) => ({ id: o, label: o }))} />
              ) : f.type === "date" ? (
                <label key={f.id} className="flex flex-col gap-1.5"><span className="text-body-strong">{f.label}</span><input type="date" className={fieldClass} onChange={(e) => setValues((v) => ({ ...v, [f.id]: e.target.value }))} /></label>
              ) : (
                <TextField key={f.id} label={`${f.label}${f.required ? "" : " (optional)"}`} inputMode={f.type === "number" ? "numeric" : undefined} value={values[f.id] ?? ""} onChange={(x) => setValues((v) => ({ ...v, [f.id]: x }))} inputClassName={f.id === "mrn" ? "font-mono" : undefined} className={f.id === "note" || f.id === "question" ? "col-span-2" : undefined} />
              ),
            )}
          </div>
        </section>
        {internalOnly ? (
          <p className="rounded-[10px] bg-muted px-3.5 py-3 text-body text-muted-foreground">Runs inside this hospital: {workflow.roles.join(", ") || "its executors"} answer it. Nothing is sent to the network.</p>
        ) : (
        <section className="flex flex-col gap-3">
          <div className="flex items-center justify-between">
            <h3 className="text-label text-faint-foreground">Send to</h3>
            <SegmentedControl aria-label="Targets" size="sm" value={mode} onChange={setMode} items={[{ id: "all", label: workflow.targets === "all" ? "All hospitals" : "All allowed" }, { id: "pick", label: "Choose" }]} />
          </div>
          {mode === "pick" ? (
            <div className="grid grid-cols-2 gap-2">
              {allowed.map((h) => (
                <Checkbox key={h.id} isSelected={picked.has(h.id)} onChange={(on) => setPicked((s) => { const n = new Set(s); on ? n.add(h.id) : n.delete(h.id); return n; })} className="rounded-[10px] border border-border px-3 py-2.5">
                  <span className="flex flex-1 flex-col">
                    <span className="text-body-strong">{h.name}</span>
                    <span className="text-meta text-faint-foreground">{h.status === "offline" ? "Offline · queued until it reconnects" : `${h.beds.free} beds free · ${h.latencyMs ?? "—"} ms`}</span>
                  </span>
                </Checkbox>
              ))}
            </div>
          ) : (
            <p className="rounded-[10px] bg-muted px-3.5 py-3 text-body text-muted-foreground">
              {allowed.length} hospitals · {workflow.nearestFirst ? "nearest first" : "all at once"} · the first {workflow.maxResponders} to accept respond. Offline hospitals receive it when they reconnect.
            </p>
          )}
        </section>
        )}
      </Form>
    </Dialog>
  );
}

export function ReviewDialog({ request, workflow, onClose }: { request: NetworkRequest; workflow?: Workflow; onClose: () => void }) {
  const { data: hospitals = [] } = useNetworkHospitals();
  const respond = useRespondRequest();
  const now = useNow(1000);
  const [note, setNote] = useState("");
  const from = hospitals.find((h) => h.id === request.fromHospitalId);
  const c = countdown(request.dueAt, now);
  const d = DANGER[request.danger];
  const labels = useMemo(() => Object.fromEntries((workflow?.fields ?? []).map((f) => [f.id, f.label])), [workflow]);
  return (
    <Dialog
      isOpen
      onOpenChange={(o) => !o && onClose()}
      title={request.title}
      description={`From ${from?.name ?? "a partner hospital"} · ${from?.node ?? ""} · sent at ${time(request.createdAt)}`}
      footer={(close) => (
        <>
          <Button variant="outline" icon={XIcon} isDisabled={respond.isPending} onPress={() => respond.mutate({ id: request.id, status: "declined", note }, { onSuccess: close })}>Decline</Button>
          <Button variant="primary" icon={CheckIcon} isDisabled={respond.isPending} onPress={() => respond.mutate({ id: request.id, status: "accepted", note }, { onSuccess: close })}>
            {respond.isPending ? "Sending…" : "Accept and reserve"}
          </Button>
        </>
      )}
    >
      <div className="flex flex-col gap-4">
        <div className="flex items-center gap-3">
          <StatusDot tone={d.tone}>{d.label}</StatusDot>
          <Chip tone={c.overdue ? "alert" : request.danger === "critical" ? "alert" : "neutral"} icon={<ClockIcon size={13} />}>{c.overdue ? `Overdue by ${c.text}` : `Answer within ${c.text}`}</Chip>
        </div>
        <dl className="grid grid-cols-2 gap-x-6 gap-y-3 rounded-[10px] border border-border bg-muted px-4 py-3.5">
          {Object.entries(request.values).map(([k, v]) => (
            <div key={k} className={cx("flex flex-col gap-0.5", (k === "note" || k === "question") && "col-span-2")}>
              <dt className="text-micro uppercase tracking-wide text-faint-foreground">{labels[k] ?? k}</dt>
              <dd className={cx("text-body-strong", k === "mrn" && "font-mono")}>{v}</dd>
            </div>
          ))}
        </dl>
        <TextField label="Message to the requesting hospital (optional)" multiline value={note} onChange={setNote} placeholder="4 units leave by ambulance at 10:05, ETA 4 h." />
      </div>
    </Dialog>
  );
}
