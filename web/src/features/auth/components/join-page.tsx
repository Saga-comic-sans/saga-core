import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { ArrowLeftIcon, CheckIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { SplashScreen } from "@/components/brand/loader";
import { Button } from "@/components/ui/button";
import { Select, TextField, fieldClass } from "@/components/ui/fields";
import { cx } from "@/lib/cx";
import { useT } from "@/i18n";
import { isApiError } from "@/shared/api/errors";
import { useJoin } from "../api/mutations";
import { JOIN_DEPARTMENTS, MIN_PASSWORD } from "../lib/join";
import { AuthLayout } from "./auth-layout";

/** Join this hospital's node with the six-digit code from an invitation: code → account. */
export function JoinPage() {
  const t = useT();
  const navigate = useNavigate();
  const join = useJoin();
  const [step, setStep] = useState(0);
  const [code, setCode] = useState(["", "", "", "", "", ""]);
  const [name, setName] = useState("");
  const [dept, setDept] = useState("cardiology");
  const [password, setPassword] = useState("");
  const [done, setDone] = useState(false);
  const codeOk = code.every((c) => /\d/.test(c));
  const steps = [t("join.stepCode"), t("join.stepAccount")];
  const fields = isApiError(join.error, 422) ? join.error.fields ?? {} : {};

  if (done) return <SplashScreen message={t("join.enrolling")} />;

  const finish = () =>
    join.mutate(
      { code: code.join(""), name: name.trim(), departmentId: dept, password },
      {
        onSuccess: () => {
          setDone(true);
          setTimeout(() => navigate({ to: "/patients" }), 2400);
        },
        onError: (e) => {
          // A wrong or used code sends the user back to the code step.
          if (isApiError(e, 404) || (isApiError(e, 422) && e.fields?.code)) setStep(0);
        },
      },
    );

  const error = join.error && (isApiError(join.error, 404) ? t("join.badCode") : isApiError(join.error, 409) ? t("join.taken") : !isApiError(join.error, 422) ? join.error.message : null);

  return (
    <AuthLayout>
      <div className="flex flex-col gap-4">
        <Link to="/login" className="flex w-fit items-center gap-1.5 text-meta text-muted-foreground hover:text-foreground"><ArrowLeftIcon size={14} />{t("join.back")}</Link>
        <h1 className="text-page-title">{t("join.title")}</h1>
        <ol className="flex items-center gap-2" aria-label={t("join.steps")}>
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
      </div>

      {error && (
        <p role="alert" className="flex items-center gap-2 rounded-panel bg-alert-soft px-3 py-2.5 text-body text-alert">
          <WarningCircleIcon size={16} weight="bold" /> {error}
        </p>
      )}

      {step === 0 && (
        <div className="flex flex-col gap-4 animate-fade-up">
          <fieldset className="flex flex-col gap-2">
            <legend className="mb-2 text-body-strong">{t("join.code")}</legend>
            <div className="flex gap-2">
              {code.map((c, i) => (
                <input
                  key={i}
                  aria-label={t("join.digit", { n: i + 1 })}
                  inputMode="numeric"
                  maxLength={1}
                  value={c}
                  autoFocus={i === 0}
                  onChange={(e) => {
                    const v = e.target.value.replace(/\D/g, "").slice(-1);
                    setCode((x) => x.map((d, j) => (j === i ? v : d)));
                    if (v) (e.target.nextElementSibling as HTMLInputElement | null)?.focus();
                  }}
                  onKeyDown={(e) => {
                    if (e.key === "Backspace" && !c) (e.currentTarget.previousElementSibling as HTMLInputElement | null)?.focus();
                  }}
                  onPaste={(e) => {
                    const digits = e.clipboardData.getData("text").replace(/\D/g, "").slice(0, 6).split("");
                    if (digits.length) {
                      e.preventDefault();
                      setCode((x) => x.map((d, j) => digits[j] ?? d));
                    }
                  }}
                  className={cx(fieldClass, "h-12 w-12 px-0 text-center font-mono text-[18px]")}
                />
              ))}
            </div>
            <span className="text-meta text-faint-foreground">{fields.code ?? t("join.codeHint")}</span>
          </fieldset>
          <Button variant="primary" isDisabled={!codeOk} onPress={() => setStep(1)}>{t("join.continue")}</Button>
        </div>
      )}
      {step === 1 && (
        <div className="flex flex-col gap-4 animate-fade-up">
          <TextField label={t("join.name")} value={name} onChange={setName} autoFocus placeholder="Dr. Amel Toumi" errorMessage={fields.name} isInvalid={!!fields.name} />
          <Select label={t("join.department")} selectedKey={dept} onSelectionChange={(k) => setDept(String(k))} options={JOIN_DEPARTMENTS.map((d) => ({ id: d.id, label: d.name }))} />
          <TextField
            label={t("join.password")}
            type="password"
            autoComplete="new-password"
            value={password}
            onChange={setPassword}
            description={t("join.passwordHint", { n: MIN_PASSWORD })}
            errorMessage={fields.password}
            isInvalid={!!fields.password}
          />
          <div className="flex gap-2">
            <Button onPress={() => setStep(0)}>{t("join.previous")}</Button>
            <Button variant="primary" className="flex-1" isDisabled={!name.trim() || !password || join.isPending} onPress={finish}>{join.isPending ? t("join.creating") : t("join.create")}</Button>
          </div>
        </div>
      )}
    </AuthLayout>
  );
}
