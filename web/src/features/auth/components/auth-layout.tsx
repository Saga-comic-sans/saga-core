import type { ReactNode } from "react";
import { CloudCheckIcon, HospitalIcon, ShareNetworkIcon } from "@phosphor-icons/react";
import { LogoAnimation } from "@/components/brand/loader";
import { Logo } from "@/components/brand/logo";
import { useT } from "@/i18n";
import { useNodeIdentity } from "../api/queries";

export function AuthLayout({ children }: { children: ReactNode }) {
  const t = useT();
  const { data: id } = useNodeIdentity();
  return (
    <main className="grid min-h-dvh grid-cols-1 bg-background lg:grid-cols-[1fr_minmax(480px,560px)]">
      <section className="dark relative hidden flex-col justify-between overflow-hidden bg-background p-12 text-foreground lg:flex" aria-label="SAGA">
        <Logo height={26} />
        <div className="flex flex-col gap-10">
          <LogoAnimation width={340} />
          <div className="flex max-w-md flex-col gap-3">
            <h1 className="text-[32px] font-semibold leading-10 tracking-tight">{t("auth.tagline")}</h1>
            <p className="text-body text-muted-foreground">{t("auth.intro")}</p>
          </div>
          <ul className="flex flex-col gap-3 text-body text-muted-foreground">
            <li className="flex items-center gap-3"><CloudCheckIcon size={18} className="shrink-0 text-primary" />{t("auth.f1")}</li>
            <li className="flex items-center gap-3"><ShareNetworkIcon size={18} className="shrink-0 text-primary" />{t("auth.f2")}</li>
            <li className="flex items-center gap-3"><HospitalIcon size={18} className="shrink-0 text-primary" />{t("auth.f3")}</li>
          </ul>
        </div>
        <span className="text-meta text-faint-foreground">{id?.node ? `${id.node} · ${id.hospital} · ` : ""}DevFest 2026 build</span>
      </section>
      <section className="flex items-center justify-center px-6 py-12">
        <div className="flex w-full max-w-sm flex-col gap-8">{children}</div>
      </section>
    </main>
  );
}
