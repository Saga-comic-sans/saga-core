import { useState } from "react";
import { PillIcon, PlusIcon } from "@phosphor-icons/react";
import { Button } from "@/components/ui/button";
import { SectionLabel } from "@/components/ui/card";
import { TextField, fieldClass } from "@/components/ui/fields";
import { Dialog } from "@/components/ui/overlays";
import { day } from "@/lib/format";
import { useT } from "@/i18n";
import { isApiError } from "@/shared/api/errors";
import { useAddMedication } from "../api/mutations";
import { useMe } from "../api/queries";
import type { Medication } from "../types";

const today = () => new Date().toLocaleDateString("en-CA"); // yyyy-mm-dd, local time

/** Current treatment: the medications not stopped. A new dose of the same drug replaces the old row. */
export function Medications({ patientId, medications, canEdit }: { patientId: string; medications: Medication[]; canEdit: boolean }) {
  const t = useT();
  const [editing, setEditing] = useState<Medication | null>(null);
  const me = useMe();
  const blank = (): Medication => ({ name: "", dose: "", frequency: "", prescribedBy: me.data?.name ?? "", since: today() });
  return (
    <section className="flex flex-col gap-2">
      <div className="flex items-center justify-between">
        <SectionLabel>{t("record.meds.title")}</SectionLabel>
        {canEdit ? <Button size="sm" variant="ghost" icon={PlusIcon} onPress={() => setEditing(blank())}>{t("record.meds.add")}</Button> : null}
      </div>
      {medications.length === 0 ? (
        <p className="text-body text-muted-foreground">{t("record.meds.empty")}</p>
      ) : (
        <ul className="divide-y divide-separator rounded-[8px] border border-border">
          {medications.map((m) => (
            <li key={`${m.name}-${m.since}`} className="flex items-center gap-3 px-3.5 py-2.5">
              <PillIcon size={16} className="shrink-0 text-faint-foreground" />
              <span className="flex min-w-0 flex-1 flex-col">
                <span className="text-body-strong">{m.name} <span className="font-mono font-normal">{m.dose}</span></span>
                <span className="text-meta text-faint-foreground">{m.frequency} · {m.prescribedBy} · {t("record.meds.since", { date: day(m.since) })}</span>
              </span>
              {canEdit ? (
                <Button size="sm" variant="ghost" onPress={() => setEditing({ ...m, prescribedBy: me.data?.name ?? m.prescribedBy, since: today() })}>
                  {t("record.meds.change")}
                </Button>
              ) : null}
            </li>
          ))}
        </ul>
      )}
      {editing ? <PrescribeDialog patientId={patientId} initial={editing} onClose={() => setEditing(null)} /> : null}
    </section>
  );
}

function PrescribeDialog({ patientId, initial, onClose }: { patientId: string; initial: Medication; onClose: () => void }) {
  const t = useT();
  const add = useAddMedication(patientId);
  const [m, setM] = useState(initial);
  const fields = isApiError(add.error, 422) ? (add.error.fields ?? {}) : {};
  const isChange = !!initial.name;
  const set = (k: keyof Medication) => (v: string) => setM({ ...m, [k]: v });
  const ready = m.name.trim() && m.dose.trim() && m.frequency.trim() && m.prescribedBy.trim() && m.since;
  return (
    <Dialog
      isOpen
      onOpenChange={(o) => !o && onClose()}
      size="sm"
      title={isChange ? t("record.meds.changeTitle", { name: initial.name }) : t("record.meds.add")}
      description={isChange ? t("record.meds.changeHint") : undefined}
      footer={(dismiss) => (
        <>
          <Button variant="ghost" onPress={dismiss}>{t("record.cancel")}</Button>
          <Button
            variant="primary"
            isDisabled={add.isPending || !ready}
            onPress={() => add.mutate({ name: m.name.trim(), dose: m.dose.trim(), frequency: m.frequency.trim(), prescribedBy: m.prescribedBy.trim(), since: m.since }, { onSuccess: dismiss })}
          >
            {add.isPending ? t("record.saving") : t("record.meds.save")}
          </Button>
        </>
      )}
    >
      <div className="flex flex-col gap-4">
        <TextField label={t("record.meds.name")} value={m.name} onChange={set("name")} isReadOnly={isChange} isRequired isInvalid={!!fields.name} errorMessage={fields.name} />
        <div className="grid grid-cols-2 gap-3">
          <TextField label={t("record.meds.dose")} placeholder="2.5 mg" value={m.dose} onChange={set("dose")} isRequired isInvalid={!!fields.dose} errorMessage={fields.dose} />
          <TextField label={t("record.meds.frequency")} placeholder="Once daily" value={m.frequency} onChange={set("frequency")} isRequired isInvalid={!!fields.frequency} errorMessage={fields.frequency} />
        </div>
        <TextField label={t("record.meds.prescribedBy")} value={m.prescribedBy} onChange={set("prescribedBy")} isRequired isInvalid={!!fields.prescribedBy} errorMessage={fields.prescribedBy} />
        <label className="flex flex-col gap-1.5">
          <span className="text-body-strong">{t("record.meds.sinceLabel")}</span>
          <input type="date" required value={m.since} onChange={(e) => setM({ ...m, since: e.target.value })} aria-invalid={!!fields.since || undefined} className={fieldClass} />
          {fields.since ? <span className="text-meta text-alert">{fields.since}</span> : null}
        </label>
      </div>
    </Dialog>
  );
}
