import { Link } from "@tanstack/react-router";
import { ArrowLeftIcon } from "@phosphor-icons/react";
import { Logo } from "@/components/brand/logo";
import { useT } from "@/i18n";
import { RegisterNode, setupUrl } from "./register-node";

/** Landing page: a hospital registers and gets its own node, then sets it up there. */
export function RegisterPage() {
  const t = useT();
  return (
    <main className="min-h-dvh bg-background px-6 py-10">
      <div className="mx-auto flex w-full max-w-md flex-col gap-8">
        <Logo height={24} />
        <div className="flex flex-col gap-2">
          <Link to="/" className="flex w-fit items-center gap-1.5 text-meta text-muted-foreground hover:text-foreground"><ArrowLeftIcon size={14} />{t("register.back")}</Link>
          <h1 className="text-page-title">{t("register.title")}</h1>
          <p className="text-body text-muted-foreground">{t("register.intro")}</p>
        </div>
        <RegisterNode onReady={(j) => window.location.assign(setupUrl(j))} />
      </div>
    </main>
  );
}
