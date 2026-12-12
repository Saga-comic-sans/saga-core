import { createFileRoute, Link } from "@tanstack/react-router";
import { ArrowRightIcon, ChartLineUpIcon, CloudCheckIcon, FileTextIcon, FirstAidKitIcon, FlowArrowIcon, HardDrivesIcon, MapTrifoldIcon, ShareNetworkIcon, ShieldCheckIcon, WifiSlashIcon, type Icon } from "@phosphor-icons/react";
import { LogoAnimation, MarkSpinner } from "@/components/brand/loader";
import { Logo, LogoMark } from "@/components/brand/logo";
import { useMe } from "@/features/auth";

export const Route = createFileRoute("/")({ component: Landing });

const FEATURES: { icon: Icon; title: string; body: string }[] = [
  { icon: FileTextIcon, title: "One live record per patient", body: "Doctors edit the medical record together, on the hospital's own node. Every change is signed, versioned and audited." },
  { icon: FirstAidKitIcon, title: "Resources the network can see", body: "Beds, ventilators, blood and medicines are tracked per department and offered to other hospitals with one switch." },
  { icon: FlowArrowIcon, title: "Workflows between hospitals", body: "Admins draw how hospitals ask each other for help: who can launch, what data is needed, who answers and how fast." },
  { icon: MapTrifoldIcon, title: "The network on a map", body: "See which hospitals are online, syncing or cut off, and what each one can share right now." },
  { icon: ChartLineUpIcon, title: "Analytics per department", body: "Admissions, occupancy, patient flow and length of stay, scoped to the department you work in." },
  { icon: ShieldCheckIcon, title: "Private by design", body: "Records never leave the hospital unless they are shared read-only, for a reason, for a limited time." },
];

const STEPS: [Icon, string, string][] = [
  [HardDrivesIcon, "Install a node", "Each hospital runs SAGA on its own server: database, sync and web console. It works on its own from day one."],
  [ShareNetworkIcon, "Join the network", "Nodes connect directly over encrypted links. Hospitals decide what they share: free beds, blood stock, workflows."],
  [WifiSlashIcon, "Keep working offline", "When a link goes down the hospital keeps working. Changes are queued and sync as soon as the link is back."],
];

function Landing() {
  const signedIn = !!useMe().data;
  const primary = signedIn ? { to: "/patients" as const, label: "Open SAGA" } : { to: "/login" as const, label: "Sign in" };
  const cta = "flex items-center gap-2 rounded-control bg-primary text-body-strong text-primary-foreground transition-shadow hover:shadow-island";
  return (
    <div className="min-h-dvh bg-background">
      <header className="sticky top-0 z-30 border-b border-border/60 bg-background/80 backdrop-blur-xl">
        <div className="mx-auto flex h-16 max-w-6xl items-center justify-between px-6">
          <Logo height={26} />
          <nav className="hidden items-center gap-7 text-body text-muted-foreground md:flex" aria-label="Landing">
            <a href="#product" className="hover:text-foreground">Product</a>
            <a href="#how" className="hover:text-foreground">How it works</a>
            <a href="#security" className="hover:text-foreground">Security</a>
          </nav>
          <div className="flex items-center gap-2">
            {!signedIn && <Link to="/join" className="hidden h-9 items-center rounded-control px-3.5 text-body-strong hover:bg-subtle sm:flex">Join a node</Link>}
            {!signedIn && <Link to="/register" className="hidden h-9 items-center rounded-control border border-border px-3.5 text-body-strong hover:bg-subtle sm:flex">Register your hospital</Link>}
            <Link to={primary.to} className={`${cta} h-9 px-3.5`}>{primary.label}<ArrowRightIcon size={14} weight="bold" /></Link>
          </div>
        </div>
      </header>

      <section className="mx-auto grid max-w-6xl items-center gap-12 px-6 pb-20 pt-20 lg:grid-cols-[1.1fr_1fr]">
        <div className="flex flex-col gap-7 animate-fade-up">
          <span className="flex w-fit items-center gap-2 rounded-full border border-border px-3 py-1 text-chip text-muted-foreground"><CloudCheckIcon size={14} className="text-primary" />8 hospitals · local-first</span>
          <h1 className="text-[52px] font-semibold leading-[56px] tracking-[-0.025em]">The hospital network that keeps working when the network doesn't.</h1>
          <p className="max-w-xl text-[17px] leading-7 text-muted-foreground">SAGA runs a complete hospital system on each hospital's own node and connects them. Patients, records, beds and blood stay local, and move to the hospitals that need them.</p>
          <div className="flex flex-wrap items-center gap-3">
            <Link to={primary.to} className={`${cta} h-11 px-5`}>{primary.label}<ArrowRightIcon size={16} weight="bold" /></Link>
            {!signedIn && <Link to="/register" className="flex h-11 items-center rounded-control border border-border px-5 text-body-strong shadow-field hover:bg-muted">Register your hospital</Link>}
            <a href="#how" className="flex h-11 items-center rounded-control border border-border px-5 text-body-strong shadow-field hover:bg-muted">How it works</a>
          </div>
        </div>
        <div className="relative flex aspect-square items-center justify-center rounded-[40px] border border-border bg-muted">
          <svg className="absolute inset-0 size-full text-input" viewBox="0 0 400 400" aria-hidden>
            {[[80, 90], [320, 110], [300, 310], [90, 300], [200, 50], [350, 210]].map(([x, y], i) => (
              <g key={i}>
                <path d={`M200 200 Q ${(200 + x) / 2 + 30} ${(200 + y) / 2 - 30} ${x} ${y}`} fill="none" stroke="currentColor" strokeWidth="1.5" strokeDasharray={i === 3 ? "4 4" : undefined} />
                <circle cx={x} cy={y} r="7" fill={i === 3 ? "var(--card)" : "var(--primary)"} stroke={i === 3 ? "var(--faint-foreground)" : "var(--card)"} strokeWidth="3" />
              </g>
            ))}
          </svg>
          <div className="relative rounded-[32px] border border-border bg-card px-10 py-9 shadow-island">
            <LogoAnimation width={260} />
          </div>
        </div>
      </section>

      <section className="border-y border-border bg-muted">
        <div className="mx-auto grid max-w-6xl grid-cols-2 gap-6 px-6 py-10 md:grid-cols-4">
          {[["8", "hospitals in the network"], ["1,284", "admissions this year in Cardiology"], ["5 s", "sync interval between nodes"], ["0", "minutes of downtime during outages"]].map(([v, l]) => (
            <div key={l} className="flex flex-col gap-1"><span className="text-metric">{v}</span><span className="text-meta text-faint-foreground">{l}</span></div>
          ))}
        </div>
      </section>

      <section id="product" className="mx-auto max-w-6xl px-6 py-20">
        <h2 className="max-w-2xl text-[32px] font-semibold leading-10 tracking-tight">Everything a hospital runs on, built for a network of them.</h2>
        <div className="mt-10 grid gap-4 md:grid-cols-2 lg:grid-cols-3">
          {FEATURES.map((f) => (
            <article key={f.title} className="flex flex-col gap-4 rounded-card border border-border bg-card p-7 shadow-island">
              <span className="flex size-10 items-center justify-center rounded-[10px] bg-primary text-primary-foreground"><f.icon size={20} weight="bold" /></span>
              <h3 className="text-section">{f.title}</h3>
              <p className="text-body text-muted-foreground">{f.body}</p>
            </article>
          ))}
        </div>
      </section>

      <section id="how" className="mx-auto max-w-6xl px-6 pb-20">
        <h2 className="text-[32px] font-semibold leading-10 tracking-tight">How it works</h2>
        <ol className="mt-10 grid gap-4 md:grid-cols-3">
          {STEPS.map(([I, t, b], i) => (
            <li key={t} className="flex flex-col gap-3 rounded-card border border-border p-7">
              <span className="flex items-center gap-3"><span className="text-label text-faint-foreground">0{i + 1}</span><I size={20} /></span>
              <h3 className="text-section">{t}</h3>
              <p className="text-body text-muted-foreground">{b}</p>
            </li>
          ))}
        </ol>
      </section>

      <section id="security" className="dark bg-background text-foreground">
        <div className="mx-auto flex max-w-6xl flex-col items-start justify-between gap-8 px-6 py-16 md:flex-row md:items-center">
          <div className="flex items-center gap-6">
            <MarkSpinner size={56} label="SAGA" />
            <div className="flex max-w-xl flex-col gap-2">
              <h2 className="text-[28px] font-semibold leading-9">Records stay in the hospital. Help travels.</h2>
              <p className="text-body text-muted-foreground">Mutual TLS between nodes, an audit trail on every read, and read-only sharing that expires.</p>
            </div>
          </div>
          <Link to={primary.to} className={`${cta} h-11 px-5`}>{primary.label}<ArrowRightIcon size={16} weight="bold" /></Link>
        </div>
      </section>

      <footer className="mx-auto flex max-w-6xl items-center justify-between px-6 py-8 text-meta text-faint-foreground">
        <span className="flex items-center gap-2"><LogoMark size={16} className="text-foreground" />SAGA · distributed hospital management</span>
        <span>DevFest 2026</span>
      </footer>
    </div>
  );
}
