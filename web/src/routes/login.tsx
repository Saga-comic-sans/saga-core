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
import { SegmentedControl } from "@/components/ui/tabs";
import { useLocale, useT, type Locale } from "@/i18n";

export const Route = createFileRoute("/login")({
  validateSearch: (s: Record<string, unknown>): { next?: string } => (typeof s.next === "string" ? { next: s.next } : {}),
  beforeLoad: () => {
    if (isSignedIn()) throw redirect({ to: "/patients" });
  },
  component: LoginPage,
});

function LoginPage() {
  const t = useT();
  const { locale, setLocale } = useLocale();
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

  if (opening) return <SplashScreen message={t("login.opening")} />;

  return (
    <AuthLayout>
      <div className="flex flex-col gap-2">
        <LogoMark size={36} className="mb-4 text-foreground lg:hidden" />
        <h1 className="text-page-title">{t("login.title", { hospital: "CHU Alger" })}</h1>
        <p className="text-body text-muted-foreground">{t("login.subtitle")}</p>
      </div>
      <Form className="flex flex-col gap-4" onSubmit={(e) => { e.preventDefault(); submit(); }} validationBehavior="aria">
        <TextField label={t("login.email")} type="email" autoComplete="username" value={email} onChange={setEmail} isRequired />
        <TextField label={t("login.password")} type="password" autoComplete="current-password" value={password} onChange={setPassword} isRequired autoFocus description={t("login.passwordHint")} />
        <div className="flex items-center justify-between">
          <Checkbox defaultSelected>{t("login.keep")}</Checkbox>
        </div>
        {error && (
          <p role="alert" className="flex items-center gap-2 rounded-panel bg-alert-soft px-3 py-2.5 text-body text-alert">
            <WarningCircleIcon size={16} weight="bold" /> {error}
          </p>
        )}
        <Button variant="primary" type="submit" isDisabled={pending} className="w-full">{pending ? t("login.checking") : t("login.submit")}</Button>
        <Button icon={FingerprintIcon} className="w-full" onPress={() => { setPassword("security-key"); setTimeout(submit, 0); }}>{t("login.key")}</Button>
      </Form>
      <div className="flex items-start gap-2 rounded-panel border border-border bg-muted px-3.5 py-3 text-meta text-muted-foreground">
        <InfoIcon size={16} className="mt-px shrink-0" />
        <span>{t("login.demo")}</span>
      </div>
      <p className="text-body text-muted-foreground">
        {t("login.new")} <Link to="/join" className="font-medium text-foreground underline decoration-input underline-offset-4 hover:decoration-foreground">{t("login.join")}</Link>
      </p>
      <SegmentedControl aria-label={t("login.language")} size="sm" value={locale} onChange={(v) => setLocale(v as Locale)} items={[{ id: "en", label: "English" }, { id: "fr", label: "Français" }, { id: "ar", label: "العربية" }]} />
    </AuthLayout>
  );
}
