import { useState } from "react";
import { CloudCheckIcon, FlaskIcon, NotePencilIcon, PlusIcon, ShareNetworkIcon, SignInIcon, ChatCircleIcon, ArrowsLeftRightIcon, type Icon } from "@phosphor-icons/react";
import { StatusDot } from "@/components/ui/badges";
import { Button } from "@/components/ui/button";
import { SectionLabel } from "@/components/ui/card";
import { Select, TextField } from "@/components/ui/fields";
import { Dialog } from "@/components/ui/overlays";
import { ago, time } from "@/lib/format";
import { useT } from "@/i18n";
import { isApiError } from "@/shared/api/errors";
import { useAddVital } from "../api/mutations";
import type { RecordEvent, Vital } from "../types";

/** Usual vitals: picking one fills its unit and normal range. */
const PRESETS: Record<string, { unit: string; range: string }> = {
  "Heart rate": { unit: "bpm", range: "60–100" },
  "Blood pressure": { unit: "mmHg", range: "90–140" },
  "SpO₂": { unit: "%", range: "≥ 95" },
  Temperature: { unit: "°C", range: "36.1–37.5" },
  "Respiratory rate": { unit: "/min", range: "12–20" },
};

/** Vital signs (Figma: SAGA / Hospital components › Vital sign). Values in Geist Mono so they line up. */
export function Vitals({ patientId, vitals, canEdit }: { patientId: string; vitals: Vital[]; canEdit: boolean }) {
  const t = useT();
  const [isAdding, setAdding] = useState(false);
  return (
    <section className="flex flex-col gap-2">
      <div className="flex items-center justify-between">
        <SectionLabel>{t("record.vitals.title")}</SectionLabel>
        {canEdit ? <Button size="sm" variant="ghost" icon={PlusIcon} onPress={() => setAdding(true)}>{t("record.vitals.add")}</Button> : null}
      </div>
      {vitals.length === 0 ? (
        <p className="text-body text-muted-foreground">{t("record.vitals.empty")}</p>
      ) : (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          {vitals.map((v) => (
            <div key={v.label} className="flex flex-col gap-1.5 rounded-[8px] border border-border bg-card px-3.5 py-3">
              <span className="text-meta text-faint-foreground">{v.label}</span>
              <span className="flex items-baseline gap-1">
                <span className="font-mono text-[22px] leading-7 tracking-tight">{v.value}</span>
                <span className="text-meta text-faint-foreground">{v.unit}</span>
              </span>
              <StatusDot tone={v.state === "critical" ? "critical" : v.state === "watch" ? "attention" : "good"} className="text-meta">
                {t(`record.vitals.${v.state}`)} · {v.range}
              </StatusDot>
            </div>
          ))}
        </div>
      )}
      <AddVitalDialog patientId={patientId} isOpen={isAdding} onOpenChange={setAdding} />
    </section>
  );
}

function AddVitalDialog({ patientId, isOpen, onOpenChange }: { patientId: string; isOpen: boolean; onOpenChange: (o: boolean) => void }) {
  const t = useT();
  const add = useAddVital(patientId);
  const empty: Vital = { label: "Heart rate", value: "", ...PRESETS["Heart rate"], state: "normal" };
  const [v, setV] = useState<Vital>(empty);
  const fields = isApiError(add.error, 422) ? (add.error.fields ?? {}) : {};
  const close = (o: boolean) => {
    if (!o) {
      add.reset();
      setV(empty);
    }
    onOpenChange(o);
  };
  return (
    <Dialog
      isOpen={isOpen}
      onOpenChange={close}
      size="sm"
      title={t("record.vitals.add")}
      footer={(dismiss) => (
        <>
          <Button variant="ghost" onPress={dismiss}>{t("record.cancel")}</Button>
          <Button variant="primary" isDisabled={add.isPending || !v.label.trim() || !v.value.trim()} onPress={() => add.mutate({ ...v, label: v.label.trim(), value: v.value.trim() }, { onSuccess: dismiss })}>
            {add.isPending ? t("record.saving") : t("record.vitals.save")}
          </Button>
        </>
      )}
    >
      <div className="flex flex-col gap-4">
        <Select
          label={t("record.vitals.label")}
          selectedKey={v.label}
          onSelectionChange={(k) => setV({ ...v, label: String(k), ...PRESETS[String(k)] })}
          options={Object.keys(PRESETS).map((k) => ({ id: k, label: k }))}
        />
        <div className="grid grid-cols-2 gap-3">
          <TextField label={t("record.vitals.value")} value={v.value} onChange={(value) => setV({ ...v, value })} isRequired isInvalid={!!fields.value} errorMessage={fields.value} inputClassName="font-mono" />
          <TextField label={t("record.vitals.unit")} value={v.unit} onChange={(unit) => setV({ ...v, unit })} />
        </div>
        <TextField label={t("record.vitals.range")} value={v.range} onChange={(range) => setV({ ...v, range })} />
        <Select
          label={t("record.vitals.state")}
          selectedKey={v.state}
          onSelectionChange={(k) => setV({ ...v, state: k as Vital["state"] })}
          options={(["normal", "watch", "critical"] as const).map((s) => ({ id: s, label: t(`record.vitals.${s}`) }))}
        />
        {v.state === "critical" ? <p className="text-meta text-alert">{t("record.vitals.criticalHint")}</p> : null}
      </div>
    </Dialog>
  );
}

const KIND: Record<RecordEvent["kind"], Icon> = { edit: NotePencilIcon, lab: FlaskIcon, share: ShareNetworkIcon, sync: CloudCheckIcon, admit: SignInIcon, comment: ChatCircleIcon, transfer: ArrowsLeftRightIcon };

export function TimelineList({ events }: { events: RecordEvent[] }) {
  return (
    <ol className="relative flex flex-col">
      {events.map((e, i) => {
        const I = KIND[e.kind];
        return (
          <li key={e.id} className="relative flex gap-4 pb-6">
            {i < events.length - 1 && <span className="absolute left-[15px] top-8 h-[calc(100%-28px)] w-px bg-border" aria-hidden />}
            <span className="relative z-10 flex size-8 shrink-0 items-center justify-center rounded-full border border-border bg-card"><I size={15} className={e.kind === "sync" ? "text-primary" : undefined} /></span>
            <span className="flex flex-col gap-0.5 pt-1">
              <span className="text-body"><span className="font-medium">{e.actor}</span> {e.text}</span>
              <span className="text-meta text-faint-foreground">{ago(e.at)} · {time(e.at)}{e.meta ? ` · ${e.meta}` : ""}</span>
            </span>
          </li>
        );
      })}
    </ol>
  );
}
