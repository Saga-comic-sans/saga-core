import { useState } from "react";
import { Form } from "react-aria-components";
import { ClockIcon, FlowArrowIcon } from "@phosphor-icons/react";
import { Button } from "@/components/ui/button";
import { StatusDot } from "@/components/ui/badges";
import { Dialog } from "@/components/ui/overlays";
import { Checkbox, Select, TextField, fieldClass } from "@/components/ui/fields";
import { SegmentedControl } from "@/components/ui/tabs";
import { isApiError } from "@/shared/api/errors";
import { useT } from "@/i18n";
import { useRunWorkflow } from "../api/mutations";
import { DANGER } from "../lib/workflows";
import type { Hospital, Workflow } from "../types";

interface RunDialogProps {
  workflow: Workflow;
  hospitals: Hospital[];
  preselect?: string;
  onClose: () => void;
}

export function RunDialog({ workflow, hospitals, preselect, onClose }: RunDialogProps) {
  const t = useT();
  const run = useRunWorkflow();
  const others = hospitals.filter((h) => h.status !== "local");
  const allowed = workflow.targets === "all" ? others : others.filter((h) => workflow.targets.includes(h.id));
  const [mode, setMode] = useState(preselect ? "pick" : "all");
  const [picked, setPicked] = useState<Set<string>>(() => new Set(preselect ? [preselect] : allowed.map((h) => h.id)));
  const [values, setValues] = useState<Record<string, string>>({});
  const d = DANGER[workflow.danger];
  const isMissing = workflow.fields.some((f) => f.required && !values[f.id]?.trim());
  const targets = mode === "all" ? allowed.map((h) => h.id) : allowed.filter((h) => picked.has(h.id)).map((h) => h.id);
  const errors = isApiError(run.error, 422) ? run.error.fields ?? {} : {};
  const set = (id: string, v: string) => setValues((x) => ({ ...x, [id]: v }));
  const label = (f: Workflow["fields"][number]) => (f.required ? f.label : t("workflows.run.optional", { label: f.label }));

  return (
    <Dialog
      isOpen
      onOpenChange={(o) => !o && onClose()}
      size="lg"
      title={<span className="flex items-center gap-2"><FlowArrowIcon size={18} />{t("workflows.run.title", { title: workflow.title })}</span>}
      description={workflow.description}
      footer={(close) => (
        <>
          <span className="me-auto flex items-center gap-2 text-meta text-muted-foreground"><ClockIcon size={14} />{t(d.answer)}</span>
          <Button variant="ghost" onPress={close}>{t("workflows.cancel")}</Button>
          <Button
            variant="primary"
            icon={FlowArrowIcon}
            isDisabled={isMissing || targets.length === 0 || run.isPending}
            onPress={() => run.mutate({ id: workflow.id, values, targets: mode === "all" ? undefined : targets }, { onSuccess: close })}
          >
            {run.isPending ? t("workflows.sending") : t("workflows.run.send", { n: targets.length })}
          </Button>
        </>
      )}
    >
      <Form className="flex flex-col gap-5" onSubmit={(e) => e.preventDefault()}>
        <div className="flex items-center gap-2">
          <StatusDot tone={d.tone}>{t(d.label)}</StatusDot>
          <span className="text-faint-foreground">·</span>
          <span className="text-meta text-muted-foreground">{t("workflows.run.by", { code: workflow.code, roles: workflow.roles.join(", ") })}</span>
        </div>
        <section className="flex flex-col gap-3">
          <h3 className="text-label text-faint-foreground">{t("workflows.run.data")}</h3>
          <div className="grid grid-cols-2 gap-3">
            {workflow.fields.map((f) =>
              f.type === "select" ? (
                <div key={f.id} className="flex flex-col gap-1.5">
                  <Select
                    label={label(f)}
                    placeholder={t("workflows.run.choose")}
                    selectedKey={values[f.id] ?? null}
                    onSelectionChange={(k) => set(f.id, String(k))}
                    options={(f.options ?? []).map((o) => ({ id: o, label: o }))}
                  />
                  {errors[`values.${f.id}`] ? <span className="text-meta text-alert">{errors[`values.${f.id}`]}</span> : null}
                </div>
              ) : f.type === "date" ? (
                <label key={f.id} className="flex flex-col gap-1.5">
                  <span className="text-body-strong">{label(f)}</span>
                  <input type="date" className={fieldClass} value={values[f.id] ?? ""} onChange={(e) => set(f.id, e.target.value)} />
                  {errors[`values.${f.id}`] ? <span className="text-meta text-alert">{errors[`values.${f.id}`]}</span> : null}
                </label>
              ) : (
                <TextField
                  key={f.id}
                  label={label(f)}
                  inputMode={f.type === "number" ? "decimal" : undefined}
                  value={values[f.id] ?? ""}
                  onChange={(x) => set(f.id, x)}
                  isInvalid={!!errors[`values.${f.id}`]}
                  errorMessage={errors[`values.${f.id}`]}
                  inputClassName={f.id === "mrn" ? "font-mono" : undefined}
                  className={f.id === "note" || f.id === "question" ? "col-span-2" : undefined}
                />
              ),
            )}
          </div>
        </section>
        <section className="flex flex-col gap-3">
          <div className="flex items-center justify-between">
            <h3 className="text-label text-faint-foreground">{t("workflows.run.sendTo")}</h3>
            <SegmentedControl
              aria-label={t("workflows.run.sendTo")}
              size="sm"
              value={mode}
              onChange={setMode}
              items={[
                { id: "all", label: t(workflow.targets === "all" ? "workflows.targets.all" : "workflows.run.allAllowed") },
                { id: "pick", label: t("workflows.run.pick") },
              ]}
            />
          </div>
          {allowed.length === 0 ? (
            <p className="rounded-[10px] bg-muted px-3.5 py-3 text-body text-muted-foreground">{t("workflows.run.noTargets")}</p>
          ) : mode === "pick" ? (
            <div className="grid grid-cols-2 gap-2">
              {allowed.map((h) => (
                <Checkbox
                  key={h.id}
                  isSelected={picked.has(h.id)}
                  onChange={(on) =>
                    setPicked((s) => {
                      const n = new Set(s);
                      if (on) n.add(h.id);
                      else n.delete(h.id);
                      return n;
                    })
                  }
                  className="rounded-[10px] border border-border px-3 py-2.5"
                >
                  <span className="flex flex-1 flex-col">
                    <span className="text-body-strong">{h.name}</span>
                    <span className="text-meta text-faint-foreground">
                      {h.status === "offline" ? t("workflows.run.offline") : t("workflows.run.hospitalLine", { free: h.beds.free, ms: h.latencyMs ?? "—" })}
                    </span>
                  </span>
                </Checkbox>
              ))}
            </div>
          ) : (
            <p className="rounded-[10px] bg-muted px-3.5 py-3 text-body text-muted-foreground">
              {t("workflows.run.allLine", { n: allowed.length, first: workflow.maxResponders })}
            </p>
          )}
          {errors.targets ? <p className="text-meta text-alert">{errors.targets}</p> : null}
        </section>
      </Form>
    </Dialog>
  );
}
