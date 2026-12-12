import { useState } from "react";
import { getRouteApi, Link, useNavigate } from "@tanstack/react-router";
import { Form } from "react-aria-components";
import { FingerprintIcon, HospitalIcon, InfoIcon, WarningCircleIcon } from "@phosphor-icons/react";
import { SplashScreen } from "@/components/brand/loader";
import { LogoMark } from "@/components/brand/logo";
import { Button } from "@/components/ui/button";
import { Checkbox, TextField } from "@/components/ui/fields";
import { SegmentedControl } from "@/components/ui/tabs";
import { useLocale, useT, type Locale } from "@/i18n";
import { useSignIn } from "../api/mutations";
import { useNodeIdentity } from "../api/queries";
import { AuthLayout } from "./auth-layout";

const route = getRouteApi("/login");

const safeNext = (next?: string) => (next && next.startsWith("/") && !next.startsWith("//") ? next : "/patients");

export function LoginPage() {
  const { data: identity } = useNodeIdentity();
  const t = useT();
  const { locale, setLocale } = useLocale();
  const { next, registered } = route.useSearch();
  const navigate = useNavigate();
  const signIn = useSignIn();
  const [email, setEmail] = useState("yacine.haddad@chu-alger.dz");
  const [password, setPassword] = useState("");
  const [opening, setOpening] = useState(false);

  const submit = () =>
    signIn.mutate(
      { email: email.trim(), password },
      {
        onSuccess: () => {
          setOpening(true);
          setTimeout(() => navigate({ to: safeNext(next) }), 2400);
        },
      },
    );

  if (opening) return <SplashScreen message={t("login.opening")} />;

  return (
    <AuthLayout>
      <div className="flex flex-col gap-2">
        <LogoMark size={36} className="mb-4 text-foreground lg:hidden" />
        <h1 className="text-page-title">{t("login.title", { hospital: identity?.hospital || "saga" })}</h1>
        <p className="text-body text-muted-foreground">{t("login.subtitle")}</p>
      </div>
      <Form className="flex flex-col gap-4" onSubmit={(e) => { e.preventDefault(); submit(); }} validationBehavior="aria">
        <TextField label={t("login.email")} type="email" autoComplete="username" value={email} onChange={setEmail} isRequired />
        <TextField label={t("login.password")} type="password" autoComplete="current-password" value={password} onChange={setPassword} isRequired autoFocus />
        <div className="flex items-center justify-between">
          <Checkbox defaultSelected>{t("login.keep")}</Checkbox>
        </div>
        {signIn.error && (
          <p role="alert" className="flex items-center gap-2 rounded-panel bg-alert-soft px-3 py-2.5 text-body text-alert">
            <WarningCircleIcon size={16} weight="bold" /> {signIn.error.message || t("login.failed")}
          </p>
        )}
        <Button variant="primary" type="submit" isDisabled={signIn.isPending} className="w-full">{signIn.isPending ? t("login.checking") : t("login.submit")}</Button>
        <span title={t("login.keySoon")} className="w-full">
          <Button icon={FingerprintIcon} className="w-full" isDisabled>{t("login.key")}</Button>
        </span>
      </Form>
      <div className="flex items-start gap-2 rounded-panel border border-border bg-muted px-3.5 py-3 text-meta text-muted-foreground">
        <InfoIcon size={16} className="mt-px shrink-0" />
        <span>{t("login.demo")}</span>
      </div>
      {registered && (
        <p role="status" className="flex items-center gap-2 rounded-panel border border-border bg-muted px-3.5 py-3 text-meta text-muted-foreground">
          <InfoIcon size={16} className="shrink-0" /> {t("login.registered")}
        </p>
      )}
      <Link to="/register" className="flex h-10 items-center justify-center gap-2 rounded-panel border border-border text-body-strong hover:bg-subtle">
        <HospitalIcon size={16} /> {t("login.register")}
      </Link>
      <p className="text-body text-muted-foreground">
        {t("login.new")} <Link to="/join" className="font-medium text-foreground underline decoration-input underline-offset-4 hover:decoration-foreground">{t("login.join")}</Link>
      </p>
      <SegmentedControl aria-label={t("login.language")} size="sm" value={locale} onChange={(v) => setLocale(v as Locale)} items={[{ id: "en", label: "English" }, { id: "fr", label: "Français" }, { id: "ar", label: "العربية" }]} />
    </AuthLayout>
  );
}
