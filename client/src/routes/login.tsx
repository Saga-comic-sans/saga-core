import { useState } from "react";
import { createFileRoute, Link, redirect, useNavigate } from "@tanstack/react-router";
import { Form } from "react-aria-components";
import { FingerprintIcon, InfoIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { AuthLayout } from "@/components/auth/auth-layout";
import { SplashScreen } from "@/components/brand/loader";
import { LogoMark } from "@/components/brand/logo";
import { Button } from "@/components/ui/button";
import { Checkbox, TextField } from "@/components/ui/fields";
import { isSignedIn, signIn } from "@/api/auth";

export const Route = createFileRoute("/login")({
  validateSearch: (s: Record<string, unknown>): { next?: string } => (typeof s.next === "string" ? { next: s.next } : {}),
  beforeLoad: () => {
    if (isSignedIn()) throw redirect({ to: "/patients" });
  },
  component: LoginPage,
});

function LoginPage() {
  const { next } = Route.useSearch();
  const navigate = useNavigate();
  const [email, setEmail] = useState("yacine.haddad@chu-alger.dz");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const [opening, setOpening] = useState(false);

  const submit = async () => {
    setError(null);
    setPending(true);
    try {
      await signIn(email, password);
      setOpening(true);
      setTimeout(() => navigate({ to: next && next.startsWith("/") ? next : "/patients" }), 2400);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not sign in.");
      setPending(false);
    }
  };

  if (opening) return <SplashScreen message="Opening your workspace on node-03" />;

  return (
    <AuthLayout>
      <div className="flex flex-col gap-2">
        <LogoMark size={36} className="mb-4 text-foreground lg:hidden" />
        <h1 className="text-page-title">Sign in to CHU Alger</h1>
        <p className="text-body text-muted-foreground">Use your hospital account. Your session stays on this node.</p>
      </div>
      <Form className="flex flex-col gap-4" onSubmit={(e) => { e.preventDefault(); submit(); }} validationBehavior="aria">
        <TextField label="Work e-mail" type="email" autoComplete="username" value={email} onChange={setEmail} isRequired />
        <TextField label="Password" type="password" autoComplete="current-password" value={password} onChange={setPassword} isRequired autoFocus description="At least 8 characters" />
        <div className="flex items-center justify-between">
          <Checkbox defaultSelected>Keep me signed in on this workstation</Checkbox>
        </div>
        {error && (
          <p role="alert" className="flex items-center gap-2 rounded-panel bg-alert-soft px-3 py-2.5 text-body text-alert">
            <WarningCircleIcon size={16} weight="bold" /> {error}
          </p>
        )}
        <Button variant="primary" type="submit" isDisabled={pending} className="w-full">{pending ? "Checking with node-03…" : "Sign in"}</Button>
        <Button icon={FingerprintIcon} className="w-full" onPress={() => { setPassword("security-key"); setTimeout(submit, 0); }}>Use a security key</Button>
      </Form>
      <div className="flex items-start gap-2 rounded-panel border border-border bg-muted px-3.5 py-3 text-meta text-muted-foreground">
        <InfoIcon size={16} className="mt-px shrink-0" />
        <span>Demo build: any staff e-mail of this node with a password of 8 characters or more. Data is mocked and stays in your browser.</span>
      </div>
      <p className="text-body text-muted-foreground">
        New hospital in the network? <Link to="/join" className="font-medium text-foreground underline decoration-input underline-offset-4 hover:decoration-foreground">Join with an enrolment code</Link>
      </p>
    </AuthLayout>
  );
}
