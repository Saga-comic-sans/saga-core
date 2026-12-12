import { useEffect, useState } from "react";
import { ArrowSquareOutIcon, CheckCircleIcon, CircleNotchIcon, HardDrivesIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { Button } from "@/components/ui/button";
import { TextField } from "@/components/ui/fields";
import { Dialog } from "@/components/ui/overlays";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import { isApiError } from "@/shared/api/errors";
import { useProvision } from "../api/mutations";
import { useProvisionStatus } from "../api/queries";
import type { ProvisionJob } from "../api/service";

export const setupUrl = (j: Pick<ProvisionJob, "webUrl" | "hospital" | "city">) =>
  `${j.webUrl}/onboarding?${new URLSearchParams({ hospital: j.hospital, city: j.city })}`;

const STEPS = ["certificates", "starting", "ready"] as const;

/** Form, then live progress, for a new hospital node. onReady gets the finished job. */
export function RegisterNode({ onReady, compact }: { onReady?: (j: ProvisionJob) => void; compact?: boolean }) {
  const t = useT();
  const provision = useProvision();
  const [hospital, setHospital] = useState("");
  const [city, setCity] = useState("");
  const [id, setId] = useState<string | null>(null);
  const status = useProvisionStatus(id);
  const job = status.data ?? provision.data;
  const fields = isApiError(provision.error, 422) ? provision.error.fields ?? {} : {};

  const ready = job?.status === "ready" ? job : null;
  useEffect(() => {
    if (ready) onReady?.(ready);
  }, [ready?.id]); // once per finished node

  if (job && id) {
    const at = STEPS.indexOf(job.step === "queued" ? "certificates" : job.step);
    return (
      <div className="flex flex-col gap-4" aria-live="polite">
        <p className="text-body text-muted-foreground">{t("register.progress", { hospital: job.hospital, node: job.id })}</p>
        <ol className="flex flex-col gap-3">
          {STEPS.map((s, i) => {
            const done = job.status === "ready" || i < at;
            const active = job.status === "provisioning" && i === at;
            return (
              <li key={s} className={cx("flex items-center gap-3 text-body", done || active ? "text-foreground" : "text-faint-foreground")}>
                {done ? <CheckCircleIcon size={18} weight="fill" className="text-primary" /> : active ? <CircleNotchIcon size={18} className="animate-spin" /> : <span className="size-[18px] rounded-full border border-border" />}
                {t(`register.step.${s}`)}
              </li>
            );
          })}
        </ol>
        {job.status === "failed" && (
          <p role="alert" className="flex items-start gap-2 rounded-panel bg-alert-soft px-3 py-2.5 text-meta text-alert">
            <WarningCircleIcon size={16} weight="bold" className="mt-px shrink-0" /> {job.error}
          </p>
        )}
        {job.status === "ready" && compact && (
          <a href={setupUrl(job)} target="_blank" rel="noreferrer" className="flex h-10 items-center justify-center gap-2 rounded-control bg-primary text-body-strong text-primary-foreground">
            {t("register.openSetup", { node: job.id })} <ArrowSquareOutIcon size={16} />
          </a>
        )}
        {job.status === "ready" && <p className="text-meta text-faint-foreground">{t("register.readyHint", { url: job.webUrl })}</p>}
      </div>
    );
  }

  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        provision.mutate({ hospital: hospital.trim(), city: city.trim() }, { onSuccess: (j) => setId(j.id || null) });
      }}
    >
      <TextField label={t("onboarding.hospital.name")} value={hospital} onChange={setHospital} autoFocus placeholder="CHU Oran" isInvalid={!!fields.hospital} errorMessage={fields.hospital} />
      <TextField label={t("onboarding.hospital.city")} value={city} onChange={setCity} isInvalid={!!fields.city} errorMessage={fields.city} />
      {provision.error && !isApiError(provision.error, 422) && (
        <p role="alert" className="flex items-center gap-2 rounded-panel bg-alert-soft px-3 py-2.5 text-meta text-alert">
          <WarningCircleIcon size={16} weight="bold" /> {provision.error.message}
        </p>
      )}
      <Button variant="primary" type="submit" icon={HardDrivesIcon} isDisabled={!hospital.trim() || !city.trim() || provision.isPending}>
        {provision.isPending ? t("register.creating") : t("register.create")}
      </Button>
      <p className="text-meta text-faint-foreground">{t("register.hint")}</p>
    </form>
  );
}

/** Network page: an admin creates the node of another hospital and hands its setup link over. */
export function AddHospitalNode({ isDisabled }: { isDisabled?: boolean }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [round, setRound] = useState(0);
  return (
    <>
      <Button icon={HardDrivesIcon} isDisabled={isDisabled} onPress={() => setOpen(true)}>{t("register.addNode")}</Button>
      <Dialog
        isOpen={open}
        onOpenChange={(o) => {
          setOpen(o);
          if (!o) setRound((r) => r + 1);
        }}
        title={t("register.addNode")}
        description={t("register.addNodeHint")}
        footer={(done) => <Button variant="ghost" onPress={done}>{t("register.close")}</Button>}
      >
        <RegisterNode key={round} compact />
      </Dialog>
    </>
  );
}
