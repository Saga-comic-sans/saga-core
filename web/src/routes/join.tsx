import { useState } from "react";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { ArrowLeftIcon, CheckIcon } from "@phosphor-icons/react";
import { AuthLayout } from "@/components/auth/auth-layout";
import { SplashScreen } from "@/components/brand/loader";
import { Button } from "@/components/ui/button";
import { Select, TextField, fieldClass } from "@/components/ui/fields";
import { joinNode } from "@/api/auth";
import { departments } from "@/lib/departments";
import { cx } from "@/lib/cx";

export const Route = createFileRoute("/join")({ component: JoinPage });

const STEPS = ["Hospital", "Enrolment code", "Your account"];
const HOSPITALS = ["CHU Alger", "EPH Blida", "CHU Béjaïa", "EPH Médéa", "CHU Batna"];

/** Join a hospital node (replaces the old onboarding): hospital → enrolment code → account. */
function JoinPage() {
  const navigate = useNavigate();
  const [step, setStep] = useState(0);
  const [hospital, setHospital] = useState("CHU Alger");
  const [code, setCode] = useState(["", "", "", "", "", ""]);
  const [name, setName] = useState("");
  const [dept, setDept] = useState("cardiology");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const codeOk = code.every((c) => /\d/.test(c));

  if (done) return <SplashScreen message={`Enrolling this workstation on ${hospital}`} />;

  const finish = async () => {
    setBusy(true);
    await joinNode({ hospital, node: "node-03", code: code.join("") });
    setDone(true);
    setTimeout(() => navigate({ to: "/patients" }), 2400);
  };

  return (
    <AuthLayout>
      <div className="flex flex-col gap-4">
        <Link to="/login" className="flex w-fit items-center gap-1.5 text-meta text-muted-foreground hover:text-foreground"><ArrowLeftIcon size={14} />Back to sign in</Link>
        <h1 className="text-page-title">Join a hospital node</h1>
        <ol className="flex items-center gap-2" aria-label="Steps">
          {STEPS.map((s, i) => (
            <li key={s} className="flex items-center gap-2" aria-current={i === step ? "step" : undefined}>
              <span className={cx("flex size-6 items-center justify-center rounded-full text-chip", i < step ? "bg-primary text-primary-foreground" : i === step ? "bg-foreground text-background" : "bg-subtle text-faint-foreground")}>
                {i < step ? <CheckIcon size={12} weight="bold" /> : i + 1}
              </span>
              <span className={cx("text-chip", i === step ? "text-foreground" : "text-faint-foreground")}>{s}</span>
              {i < STEPS.length - 1 && <span className="h-px w-5 bg-border" />}
            </li>
          ))}
        </ol>
      </div>

      {step === 0 && (
        <div className="flex flex-col gap-4 animate-fade-up">
          <Select label="Hospital" selectedKey={hospital} onSelectionChange={(k) => setHospital(String(k))} options={HOSPITALS.map((h) => ({ id: h, label: h }))} />
          <p className="text-meta text-faint-foreground">Your IT team installed a SAGA node in this hospital. This workstation will connect to it over the hospital network.</p>
          <Button variant="primary" onPress={() => setStep(1)}>Continue</Button>
        </div>
      )}
      {step === 1 && (
        <div className="flex flex-col gap-4 animate-fade-up">
          <fieldset className="flex flex-col gap-2">
            <legend className="mb-2 text-body-strong">Enrolment code</legend>
            <div className="flex gap-2">
              {code.map((c, i) => (
                <input
                  key={i}
                  aria-label={`Digit ${i + 1}`}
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
            <span className="text-meta text-faint-foreground">Six digits from the enrolment sheet your administrator gave you. Any six digits work in this demo.</span>
          </fieldset>
          <div className="flex gap-2">
            <Button onPress={() => setStep(0)}>Back</Button>
            <Button variant="primary" className="flex-1" isDisabled={!codeOk} onPress={() => setStep(2)}>Verify code</Button>
          </div>
        </div>
      )}
      {step === 2 && (
        <div className="flex flex-col gap-4 animate-fade-up">
          <TextField label="Full name" value={name} onChange={setName} autoFocus placeholder="Dr. Amel Toumi" />
          <Select label="Department" selectedKey={dept} onSelectionChange={(k) => setDept(String(k))} options={departments.map((d) => ({ id: d.id, label: d.name }))} />
          <TextField label="Choose a password" type="password" description="At least 12 characters. You will add a security key next." />
          <div className="flex gap-2">
            <Button onPress={() => setStep(1)}>Back</Button>
            <Button variant="primary" className="flex-1" isDisabled={!name.trim() || busy} onPress={finish}>{busy ? "Enrolling…" : "Create account and open SAGA"}</Button>
          </div>
        </div>
      )}
    </AuthLayout>
  );
}
