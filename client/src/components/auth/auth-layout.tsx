import type { ReactNode } from "react";
import { CloudCheckIcon, HospitalIcon, ShareNetworkIcon } from "@phosphor-icons/react";
import { LogoAnimation } from "@/components/brand/loader";
import { Logo } from "@/components/brand/logo";

/** Split auth layout: brand panel on Ink (dark tokens) and the form on white. */
export function AuthLayout({ children }: { children: ReactNode }) {
  return (
    <main className="grid min-h-dvh grid-cols-1 bg-background lg:grid-cols-[1fr_minmax(480px,560px)]">
      <section className="dark relative hidden flex-col justify-between overflow-hidden bg-background p-12 text-foreground lg:flex" aria-label="SAGA">
        <Logo height={26} />
        <div className="flex flex-col gap-10">
          <LogoAnimation width={340} />
          <div className="flex max-w-md flex-col gap-3">
            <h1 className="text-[32px] font-semibold leading-10 tracking-tight">Every hospital runs on its own. Together they are a network.</h1>
            <p className="text-body text-muted-foreground">SAGA keeps patient records, resources and requests on your hospital's node first, then syncs with the hospitals that need them.</p>
          </div>
          <ul className="flex flex-col gap-3 text-body text-muted-foreground">
            <li className="flex items-center gap-3"><CloudCheckIcon size={18} className="text-primary" />Works offline: the node keeps running when the link is down</li>
            <li className="flex items-center gap-3"><ShareNetworkIcon size={18} className="text-primary" />Blood, beds and equipment shared across 8 hospitals</li>
            <li className="flex items-center gap-3"><HospitalIcon size={18} className="text-primary" />One record per patient, signed and audited</li>
          </ul>
        </div>
        <span className="text-meta text-faint-foreground">node-03 · CHU Alger · DevFest 2026 build</span>
      </section>
      <section className="flex items-center justify-center px-6 py-12">
        <div className="flex w-full max-w-sm flex-col gap-8">{children}</div>
      </section>
    </main>
  );
}
