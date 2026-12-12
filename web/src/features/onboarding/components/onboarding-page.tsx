import { useMemo, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { CheckIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { Logo } from "@/components/brand/logo";
import { Button } from "@/components/ui/button";
import { Select, TextField } from "@/components/ui/fields";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import { isApiError } from "@/shared/api/errors";
import { useSetup } from "../api/mutations";
import { HOSPITAL_KINDS, MIN_PASSWORD, defaultDepartments, withIds, type DraftDepartment } from "../lib/catalog";
import type { SetupInput } from "../types";
import { DepartmentsStep } from "./departments-step";
import { RolesStep } from "./roles-step";
import { TeamStep } from "./team-step";

type Hospital = SetupInput["hospital"];
type Admin = SetupInput["admin"];

export function OnboardingPage({ resume, prefill = {} }: { resume: boolean; prefill?: { hospital?: string; city?: string } }) {
  const t = useT();
  const navigate = useNavigate();
  const setup = useSetup();
  const [step, setStep] = useState(resume ? 3 : 0);
  const [hospital, setHospital] = useState<Hospital>({ name: prefill.hospital ?? "", kind: "chu", city: prefill.city ?? "", wilaya: prefill.city ?? "" });
  const [drafts, setDrafts] = useState<DraftDepartment[]>(defaultDepartments);
  const [admin, setAdmin] = useState<Admin>({ name: "", title: "", email: "", password: "", departmentId: "" });
  const departments = useMemo(() => withIds(drafts.filter((d) => d.name.trim())), [drafts]);
  const adminDept = departments.some((d) => d.id === admin.departmentId) ? admin.departmentId : departments[0]?.id ?? "";
  const fields = isApiError(setup.error, 422) ? setup.error.fields ?? {} : {};
  const steps = [t("onboarding.step.hospital"), t("onboarding.step.departments"), t("onboarding.step.account"), t("onboarding.step.roles"), t("onboarding.step.team")];

  const hospitalOk = hospital.name.trim() && hospital.city.trim() && hospital.wilaya.trim();
  const adminOk = admin.name.trim() && /.+@.+\..+/.test(admin.email) && admin.password.length >= MIN_PASSWORD && adminDept;

  const submit = () =>
    setup.mutate(
      {
        hospital,
        admin: { ...admin, departmentId: adminDept },
        departments: departments.map(({ id, name, head, beds, floor }) => ({ id, name: name.trim(), head, beds, floor })),
      },
      {
        onSuccess: () => setStep(3),
        onError: (e) => {
          const f = isApiError(e, 422) ? Object.keys(e.fields ?? {}) : [];
          if (f.some((k) => k.startsWith("hospital."))) setStep(0);
          else if (f.some((k) => k.startsWith("departments"))) setStep(1);
        },
      },
    );

  const error =
    setup.error && !isApiError(setup.error, 422) ? (isApiError(setup.error, 409) ? t("onboarding.alreadySetUp") : setup.error.message) : null;

  return (
    <main className="min-h-dvh bg-background px-6 py-10">
      <div className="mx-auto flex w-full max-w-3xl flex-col gap-8">
        <header className="flex flex-col gap-6">
          <Logo height={24} />
          <div className="flex flex-col gap-1">
            <h1 className="text-page-title">{t("onboarding.title")}</h1>
            <p className="text-body text-muted-foreground">{t("onboarding.intro")}</p>
          </div>
          <ol className="flex flex-wrap items-center gap-2" aria-label={t("onboarding.steps")}>
            {steps.map((s, i) => (
              <li key={s} className="flex items-center gap-2" aria-current={i === step ? "step" : undefined}>
                <span className={cx("flex size-6 items-center justify-center rounded-full text-chip", i < step ? "bg-primary text-primary-foreground" : i === step ? "bg-foreground text-background" : "bg-subtle text-faint-foreground")}>
                  {i < step ? <CheckIcon size={12} weight="bold" /> : i + 1}
                </span>
                <span className={cx("text-chip", i === step ? "text-foreground" : "text-faint-foreground")}>{s}</span>
                {i < steps.length - 1 && <span className="h-px w-5 bg-border" />}
              </li>
            ))}
          </ol>
        </header>

        {error && (
          <p role="alert" className="flex items-center gap-2 rounded-panel bg-alert-soft px-3 py-2.5 text-body text-alert">
            <WarningCircleIcon size={16} weight="bold" /> {error}
          </p>
        )}

        {step === 0 && (
          <section className="flex flex-col gap-4 animate-fade-up" aria-label={steps[0]}>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <TextField label={t("onboarding.hospital.name")} value={hospital.name} onChange={(name) => setHospital({ ...hospital, name })} autoFocus placeholder="CHU Alger" isInvalid={!!fields["hospital.name"]} errorMessage={fields["hospital.name"]} />
              <Select
                label={t("onboarding.hospital.kind")}
                selectedKey={hospital.kind}
                onSelectionChange={(k) => setHospital({ ...hospital, kind: k as Hospital["kind"] })}
                options={HOSPITAL_KINDS.map((k) => ({ id: k, label: t(`onboarding.kind.${k}`) }))}
              />
              <TextField label={t("onboarding.hospital.city")} value={hospital.city} onChange={(city) => setHospital({ ...hospital, city })} isInvalid={!!fields["hospital.city"]} errorMessage={fields["hospital.city"]} />
              <TextField label={t("onboarding.hospital.wilaya")} value={hospital.wilaya} onChange={(wilaya) => setHospital({ ...hospital, wilaya })} isInvalid={!!fields["hospital.wilaya"]} errorMessage={fields["hospital.wilaya"]} />
            </div>
            <div className="flex justify-end">
              <Button variant="primary" isDisabled={!hospitalOk} onPress={() => setStep(1)}>{t("onboarding.continue")}</Button>
            </div>
          </section>
        )}

        {step === 1 && (
          <DepartmentsStep drafts={drafts} onChange={setDrafts} fields={fields} onBack={() => setStep(0)} onNext={() => setStep(2)} />
        )}

        {step === 2 && (
          <section className="flex flex-col gap-4 animate-fade-up" aria-label={steps[2]}>
            <p className="text-body text-muted-foreground">{t("onboarding.account.intro")}</p>
            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <TextField label={t("onboarding.account.name")} value={admin.name} onChange={(name) => setAdmin({ ...admin, name })} autoFocus placeholder="Dr. Yacine Haddad" isInvalid={!!fields["admin.name"]} errorMessage={fields["admin.name"]} />
              <TextField label={t("onboarding.account.title")} value={admin.title ?? ""} onChange={(title) => setAdmin({ ...admin, title })} placeholder={t("onboarding.account.titleHint")} />
              <TextField label={t("onboarding.account.email")} type="email" autoComplete="email" value={admin.email} onChange={(email) => setAdmin({ ...admin, email })} isInvalid={!!fields["admin.email"]} errorMessage={fields["admin.email"]} />
              <Select
                label={t("onboarding.account.department")}
                selectedKey={adminDept}
                onSelectionChange={(k) => setAdmin({ ...admin, departmentId: String(k) })}
                options={departments.map((d) => ({ id: d.id, label: d.name }))}
              />
              <TextField
                label={t("onboarding.account.password")}
                type="password"
                autoComplete="new-password"
                value={admin.password}
                onChange={(password) => setAdmin({ ...admin, password })}
                description={t("onboarding.account.passwordHint", { n: MIN_PASSWORD })}
                isInvalid={!!fields["admin.password"]}
                errorMessage={fields["admin.password"]}
              />
            </div>
            <div className="flex justify-between gap-2">
              <Button onPress={() => setStep(1)}>{t("onboarding.back")}</Button>
              <Button variant="primary" isDisabled={!adminOk || setup.isPending} onPress={submit}>
                {setup.isPending ? t("onboarding.account.creating") : t("onboarding.account.create")}
              </Button>
            </div>
          </section>
        )}

        {step === 3 && <RolesStep onNext={() => setStep(4)} />}
        {step === 4 && <TeamStep onBack={() => setStep(3)} onFinish={() => navigate({ to: "/network" })} />}
      </div>
    </main>
  );
}
