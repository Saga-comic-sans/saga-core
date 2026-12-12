import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";
import { ChatCircleDotsIcon, CheckIcon, DownloadSimpleIcon, ShareNetworkIcon, WarningCircleIcon, XIcon } from "@phosphor-icons/react";
import { Avatar, AvatarStack } from "@/components/ui/avatar";
import { Button, IconButton } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Chip } from "@/components/ui/badges";
import { TextField, fieldClass } from "@/components/ui/fields";
import { Dialog, Tooltip } from "@/components/ui/overlays";
import { Skeleton } from "@/components/ui/feedback";
import { deptName } from "@/lib/departments";
import { day } from "@/lib/format";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import { isApiError } from "@/shared/api/errors";
import { ageOf, fullName } from "@/shared/lib/patient";
import { DisabledReason } from "@/shared/components/common/disabled-reason";
import { usePatient, usePeerHospitals } from "../api/queries";
import { useRevokeShare, useShareRecord, useSignRecord } from "../api/mutations";
import { SHARE_DEFAULT_DAYS, SHARE_MAX_DAYS, dateInDays, expiryOf } from "../lib/share";
import type { Patient, RecordPresence } from "../types";
import { useCan } from "@/shared/lib/use-can";

export function Identity({ patient, present, isSharing, onSharingChange }: { patient: Patient; present: RecordPresence[]; isSharing: boolean; onSharingChange: (open: boolean) => void }) {
  const t = useT();
  const navigate = useNavigate();
  const sign = useSignRecord(patient.id);
  const can = useCan();
  const { refetch } = usePatient(patient.id);
  const live = patient.versions.find((v) => v.label.includes("live"));
  const handleSign = () =>
    sign.mutate(undefined, {
      onError: (e) => {
        if (isApiError(e, 409)) toast.error(t("record.signConflict"), { action: { label: t("record.reload"), onClick: () => refetch() } });
      },
    });
  return (
    <Card className="no-print flex flex-wrap items-center justify-between gap-4 px-6 py-4 lg:flex-nowrap lg:gap-6">
      <div className="flex min-w-0 items-center gap-4">
        <Avatar name={fullName(patient)} size="lg" />
        <div className="flex shrink-0 flex-col">
          <span className="text-section">{fullName(patient)}</span>
          <span className="text-meta text-faint-foreground">
            {patient.sex} · {ageOf(patient.dob)} years · {deptName(patient.departmentId)}{patient.bed ? ` · Bed ${patient.bed}` : ""}
          </span>
        </div>
        <div className="ms-4 hidden min-w-0 items-center gap-2 overflow-hidden xl:flex [&>*]:shrink-0">
          <Chip tone="outline" className="font-mono">MRN {patient.mrn}</Chip>
          {patient.allergies.map((a) => (
            <Chip key={a} tone="alert" icon={<WarningCircleIcon size={13} weight="bold" />}>{a} allergy</Chip>
          ))}
          <Chip tone="outline" icon={<span className="size-2 rounded-[2px] bg-primary" />} className="hidden font-mono 2xl:inline-flex">{t("record.local")}</Chip>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-3 lg:shrink-0">
        {present.length > 0 ? (
          <>
            <Tooltip content={present.map((p) => `${p.name} · ${p.editing ? t("record.presence.editing") : t("record.presence.viewing")}`).join(", ")}>
              <span className="flex items-center gap-2" tabIndex={0} aria-label={t("record.presence.here", { n: present.length })}>
                <AvatarStack names={present.map((p) => p.name)} size="sm" />
                <span className="hidden text-meta text-muted-foreground 2xl:inline">
                  {present.some((p) => p.editing) ? t("record.presence.editingNow", { n: present.filter((p) => p.editing).length }) : t("record.presence.here", { n: present.length })}
                </span>
              </span>
            </Tooltip>
            <span className="h-6 w-px bg-border" aria-hidden />
          </>
        ) : null}
        <Tooltip content="Ask the assistant about this patient">
          <IconButton variant="outline" icon={ChatCircleDotsIcon} aria-label="Ask the assistant" onPress={() => navigate({ to: "/assistant", search: { patient: patient.id } })} />
        </Tooltip>
        <Button icon={DownloadSimpleIcon} onPress={() => window.print()}>Export PDF</Button>
        {can("share", "record", patient.departmentId, true) && <Button icon={ShareNetworkIcon} onPress={() => onSharingChange(true)}>Share with hospital</Button>}
        <DisabledReason reason={patient.recordSigned ? t("record.alreadySigned", { version: live?.label.replace(" · live", "") ?? "" }) : undefined}>
          <Button variant="primary" icon={CheckIcon} isDisabled={patient.recordSigned || sign.isPending} onPress={handleSign}>
            {patient.recordSigned ? t("record.signed") : sign.isPending ? t("record.signing") : "Sign entry"}
          </Button>
        </DisabledReason>
      </div>
      <ShareDialog patient={patient} isOpen={isSharing} onOpenChange={onSharingChange} />
    </Card>
  );
}

function ShareDialog({ patient, isOpen, onOpenChange }: { patient: Patient; isOpen: boolean; onOpenChange: (o: boolean) => void }) {
  const t = useT();
  const hospitals = usePeerHospitals();
  const share = useShareRecord(patient.id);
  const revoke = useRevokeShare(patient.id);
  const hospitalName = (id: string) => hospitals.data?.find((h) => h.id === id)?.name ?? id;
  const [picked, setPick] = useState("");
  const [purpose, setPurpose] = useState("");
  const [until, setUntil] = useState(() => dateInDays(SHARE_DEFAULT_DAYS));
  const pick = picked || hospitals.data?.find((h) => h.status !== "offline")?.id || "";
  const fields = isApiError(share.error, 422) ? (share.error.fields ?? {}) : {};
  const sharedWith = new Map(patient.shares.map((s) => [s.hospitalId, s]));
  const close = (o: boolean) => {
    if (!o) {
      share.reset();
      setPurpose("");
      setUntil(dateInDays(SHARE_DEFAULT_DAYS));
    }
    onOpenChange(o);
  };
  return (
    <Dialog
      isOpen={isOpen}
      onOpenChange={close}
      title={`Share ${fullName(patient)}'s record`}
      description={t("record.share.description")}
      footer={(dismiss) => (
        <>
          <Button variant="ghost" onPress={dismiss}>Cancel</Button>
          <Button
            variant="primary"
            icon={ShareNetworkIcon}
            isDisabled={share.isPending || !pick || !purpose.trim() || !until}
            onPress={() => share.mutate({ hospitalId: pick, purpose: purpose.trim(), expiresAt: expiryOf(until) }, { onSuccess: dismiss })}
          >
            {share.isPending ? "Sharing…" : "Share read-only"}
          </Button>
        </>
      )}
    >
      <div className="flex flex-col gap-4">
        {patient.shares.length > 0 && (
          <section className="flex flex-col gap-1.5" aria-label={t("record.share.active")}>
            <span className="text-body-strong">{t("record.share.active")}</span>
            <ul className="flex flex-col divide-y divide-separator rounded-[10px] border border-border">
              {patient.shares.map((s) => (
                <li key={s.id} className="flex items-center gap-3 px-3.5 py-2">
                  <span className="flex min-w-0 flex-1 flex-col">
                    <span className="text-body-strong">{hospitalName(s.hospitalId)}</span>
                    <span className="truncate text-meta text-faint-foreground">{s.purpose} · {t("record.share.until", { date: day(s.expiresAt) })}</span>
                  </span>
                  <Button size="sm" variant="ghost" icon={XIcon} isDisabled={revoke.isPending} onPress={() => revoke.mutate(s.id)}>
                    {t("record.share.revoke")}
                  </Button>
                </li>
              ))}
            </ul>
          </section>
        )}
        {hospitals.isLoading && <div className="flex flex-col gap-1.5">{Array.from({ length: 4 }, (_, i) => <Skeleton key={i} className="h-14 w-full rounded-[10px]" />)}</div>}
        {hospitals.isError && (
          <p role="alert" className="flex items-center justify-between gap-2 text-body text-muted-foreground">
            {t("record.share.hospitalsError")}
            <Button size="sm" onPress={() => hospitals.refetch()}>{t("patients.retry")}</Button>
          </p>
        )}
        {hospitals.data?.length === 0 && <p className="text-body text-muted-foreground">{t("record.share.noHospitals")}</p>}
        {hospitals.data && hospitals.data.length > 0 && (
          <ul className="flex max-h-72 flex-col gap-1.5 overflow-y-auto" role="radiogroup" aria-label="Hospital">
            {hospitals.data.map((h) => {
              const active = sharedWith.get(h.id);
              const off = h.status === "offline";
              return (
                <li key={h.id}>
                  <button
                    type="button"
                    role="radio"
                    aria-checked={pick === h.id}
                    disabled={off}
                    title={off ? t("record.share.offline") : undefined}
                    onClick={() => setPick(h.id)}
                    className={cx(
                      "flex w-full items-center gap-3 rounded-[10px] border px-3.5 py-2.5 text-left outline-none transition-colors focus-visible:outline-2 focus-visible:outline-ring disabled:opacity-45",
                      pick === h.id ? "border-primary ring-1 ring-primary" : "border-border hover:bg-muted",
                    )}
                  >
                    <span className={cx("size-2.5 rounded-full", h.status === "online" ? "bg-primary" : h.status === "syncing" ? "bg-foreground" : "border border-faint-foreground")} />
                    <span className="flex flex-1 flex-col">
                      <span className="text-body-strong">{h.name}</span>
                      <span className="text-meta text-faint-foreground">{h.node} · {off ? "offline" : `${h.latencyMs ?? "—"} ms`}</span>
                    </span>
                    {active ? <Chip tone="neutral">{t("record.share.until", { date: day(active.expiresAt) })}</Chip> : null}
                  </button>
                </li>
              );
            })}
          </ul>
        )}
        {fields.hospitalId ? <p className="text-meta text-alert">{fields.hospitalId}</p> : null}
        <TextField
          label={t("record.share.purpose")}
          placeholder={t("record.share.purposeHint")}
          value={purpose}
          onChange={setPurpose}
          isRequired
          isInvalid={!!fields.purpose}
          errorMessage={fields.purpose}
        />
        <label className="flex flex-col gap-1.5">
          <span className="text-body-strong">{t("record.share.expires")}</span>
          <input
            type="date"
            required
            value={until}
            min={dateInDays(0)}
            max={dateInDays(SHARE_MAX_DAYS)}
            onChange={(e) => setUntil(e.target.value)}
            aria-invalid={!!fields.expiresAt || undefined}
            className={fieldClass}
          />
          <span className={cx("text-meta", fields.expiresAt ? "text-alert" : "text-faint-foreground")}>{fields.expiresAt ?? t("record.share.expiresHint", { max: SHARE_MAX_DAYS })}</span>
        </label>
      </div>
    </Dialog>
  );
}
