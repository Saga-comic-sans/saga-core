import { Fragment, useRef, useState, type ReactNode } from "react";
import { BedIcon, CertificateIcon, ClockCountdownIcon, DropIcon, FileTextIcon, FlowArrowIcon, ShareNetworkIcon, WindIcon, type Icon } from "@phosphor-icons/react";
import { StatusDot, type StatusTone } from "@/components/ui/badges";
import { Switch } from "@/components/ui/fields";
import { cx } from "@/lib/cx";
import { useT, type MessageKey } from "@/i18n";
import { HOSPITALS, type DemoStatus } from "../lib/demo-network";
import { EASE_OUT, gsap, isRtl, marquee, prefersReducedMotion, revealHeading, ScrollTrigger, useGSAP } from "../lib/gsap";

const tone: Record<DemoStatus, StatusTone> = { local: "good", online: "good", syncing: "attention", offline: "neutral" };

const label = "font-mono text-[13px] leading-5 text-faint-foreground";
const h2 = "text-balance text-[32px] font-semibold leading-[38px] tracking-[-0.03em] sm:text-[52px] sm:leading-[58px]";
const wrap = "mx-auto max-w-6xl px-4 sm:px-6";

/** A heading that resolves word by word as it enters (the page's signature). */
function Heading({ id, children, className }: { id: string; children: ReactNode; className?: string }) {
  const ref = useRef<HTMLHeadingElement>(null);
  useGSAP(() => {
    if (prefersReducedMotion()) return;
    const split = revealHeading(ref.current);
    return () => split?.revert();
  });
  return (
    <h2 ref={ref} id={id} className={cx(h2, className)}>
      {children}
    </h2>
  );
}

/** Two copies of a list sliding endlessly; the second copy is hidden from assistive tech. Static and wrapped under reduced motion. */
function Marquee({ seconds, className, children }: { seconds: number; className?: string; children: (copy: number) => ReactNode }) {
  const root = useRef<HTMLDivElement>(null);
  const track = useRef<HTMLDivElement>(null);
  useGSAP(() => {
    if (prefersReducedMotion() || !root.current || !track.current) return;
    return marquee(root.current, track.current, seconds);
  });
  return (
    <div ref={root} className={cx("overflow-hidden [mask-image:linear-gradient(90deg,transparent,black_6%,black_94%,transparent)]", className)}>
      <div ref={track} className="flex w-max gap-3 motion-reduce:w-auto motion-reduce:flex-wrap motion-reduce:justify-center">
        <div className="flex shrink-0 gap-3 motion-reduce:flex-wrap motion-reduce:justify-center">{children(0)}</div>
        <div className="flex shrink-0 gap-3 motion-reduce:hidden" aria-hidden>
          {children(1)}
        </div>
      </div>
    </div>
  );
}

/** butter's logo wall, as the hospitals of the demo network. */
export function HospitalTicker() {
  const t = useT();
  return (
    <section aria-labelledby="ticker-label" className="flex flex-col items-center gap-5 pb-24 sm:pb-32">
      <p id="ticker-label" className={label}>
        {t("landing.ticker.label")}
      </p>
      <Marquee seconds={45} className="w-full">
        {(copy) =>
          HOSPITALS.map((h) => (
            <span key={`${copy}-${h.id}`} className="flex shrink-0 items-center gap-2.5 whitespace-nowrap rounded-full border border-border bg-card px-4 py-2.5">
              <StatusDot tone={tone[h.status]} className="text-body-strong">
                {h.name}
              </StatusDot>
              <span className="font-mono text-[12px] text-faint-foreground">{h.node}</span>
            </span>
          ))
        }
      </Marquee>
    </section>
  );
}

type BoardState = "sent" | "queued" | "delivered" | "accepted";
const BOARD: { time: string; from: string; to: string; what: MessageKey; state: BoardState }[] = [
  { time: "09:42", from: "CHU Alger", to: "CHU Oran", what: "landing.board.oneg", state: "queued" },
  { time: "09:44", from: "CHU Alger", to: "CHU Oran", what: "landing.board.oneg", state: "delivered" },
  { time: "09:47", from: "CHU Oran", to: "CHU Alger", what: "landing.board.oneg", state: "accepted" },
  { time: "09:51", from: "CHU Sétif", to: "CHU Constantine", what: "landing.board.vent", state: "sent" },
  { time: "09:58", from: "CHU Tlemcen", to: "CHU Alger", what: "landing.board.icu", state: "accepted" },
];
const stateStyle: Record<BoardState, string> = {
  sent: "bg-foreground text-background",
  queued: "bg-foreground text-background",
  delivered: "bg-subtle text-foreground",
  accepted: "bg-primary text-primary-foreground",
};

/** A departure board of requests between hospitals. Rows flip in, then each state flips into place. */
export function RequestBoard() {
  const t = useT();
  const ref = useRef<HTMLElement>(null);
  useGSAP(
    () => {
      if (prefersReducedMotion()) return;
      const q = gsap.utils.selector(ref);
      const tl = gsap.timeline({ scrollTrigger: { trigger: q("[data-board]")[0], start: "top 75%", once: true }, defaults: { ease: "power3.out" } });
      q("[data-board-row]").forEach((row, i) => {
        tl.from(row.querySelectorAll("[data-flap]"), { rotationX: -90, autoAlpha: 0, duration: 0.55, stagger: 0.05, transformOrigin: "50% 0%" }, i * 0.12);
      });
      tl.from(q("[data-flap-state]"), { rotationX: 90, autoAlpha: 0, duration: 0.5, stagger: 0.18, ease: "back.out(1.6)", transformOrigin: "50% 100%" }, ">-0.1");
    },
    { scope: ref },
  );
  const cell = "rounded-control bg-muted px-4 py-3.5 sm:py-4";
  return (
    <section ref={ref} id="board" aria-labelledby="board-title" className={cx(wrap, "scroll-mt-24 pb-24 sm:pb-32")}>
      <div className="mb-6 flex flex-wrap items-end justify-between gap-3">
        <Heading id="board-title">{t("landing.board.title")}</Heading>
        <p className={label}>{t("landing.board.meta")}</p>
      </div>
      <div data-board className="dark overflow-x-auto rounded-card bg-background p-2 text-foreground sm:p-3">
        {/* Phone: each row becomes a two-column card (time | state, from | to, request); roles keep it a table for assistive tech. */}
        <table role="table" className="w-full border-separate border-spacing-1 [perspective:900px] max-sm:block sm:min-w-[760px]">
          <thead role="rowgroup" className="max-sm:sr-only">
            <tr role="row" className="font-mono text-[12px] text-faint-foreground">
              {(["time", "from", "to", "request", "state"] as const).map((c) => (
                <th key={c} role="columnheader" scope="col" className="px-4 pb-2 pt-1 text-start font-normal">
                  {t(`landing.board.${c}`)}
                </th>
              ))}
            </tr>
          </thead>
          <tbody role="rowgroup" className="max-sm:flex max-sm:flex-col max-sm:gap-3">
            {BOARD.map((r) => (
              <tr key={r.time} role="row" data-board-row className="max-sm:grid max-sm:grid-cols-2 max-sm:gap-1">
                <td role="cell" className="p-0">
                  <div data-flap className={cx(cell, "font-mono text-[17px]")}>
                    {r.time}
                  </div>
                </td>
                <td role="cell" className="p-0">
                  <div data-flap className={cx(cell, "text-[17px] font-medium")}>
                    {r.from}
                  </div>
                </td>
                <td role="cell" className="p-0">
                  <div data-flap className={cx(cell, "text-[17px] font-medium")}>
                    {r.to}
                  </div>
                </td>
                <td role="cell" className="p-0 max-sm:col-span-2">
                  <div data-flap className={cx(cell, "text-[17px] text-muted-foreground")}>
                    {t(r.what)}
                  </div>
                </td>
                <td role="cell" className="w-52 p-0 max-sm:col-start-2 max-sm:row-start-1 max-sm:w-auto">
                  <div data-flap-state className={cx("rounded-control px-4 py-3.5 font-mono text-[15px] font-medium sm:py-4", stateStyle[r.state])}>
                    {t(`landing.board.${r.state}`)}
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

/** One large sentence with live UI chips between the words; the words resolve as the visitor scrolls. */
export function Statement() {
  const t = useT();
  const ref = useRef<HTMLParagraphElement>(null);
  useGSAP(() => {
    if (prefersReducedMotion() || !ref.current) return;
    gsap.fromTo(
      ref.current.querySelectorAll("[data-word]"),
      { opacity: 0.12, filter: "blur(8px)" },
      { opacity: 1, filter: "blur(0px)", stagger: 0.1, ease: "none", scrollTrigger: { trigger: ref.current, start: "top 82%", end: "bottom 50%", scrub: 0.6 } },
    );
  });
  const chip = "mx-1 inline-flex translate-y-[-0.12em] items-center rounded-full px-3.5 py-2 align-middle text-[14px] font-medium leading-5 tracking-normal sm:text-[15px]";
  const chips: Record<string, ReactNode> = {
    "{node}": <span className={cx(chip, "bg-subtle font-mono")}>node-03</span>,
    "{beds}": <span className={cx(chip, "bg-primary text-primary-foreground")}>{t("landing.statement.beds")}</span>,
    "{queued}": <span className={cx(chip, "bg-foreground font-mono text-background")}>{t("landing.story.queued")}</span>,
  };
  return (
    <section aria-label={t("landing.statement.label")} className={cx(wrap, "pb-24 sm:pb-36")}>
      <p ref={ref} className="text-[30px] font-semibold leading-[40px] tracking-[-0.03em] sm:text-[52px] sm:leading-[64px] lg:text-[56px] lg:leading-[68px]">
        {t("landing.statement.text")
          .split(" ")
          .map((w, i) => (
            <Fragment key={i}>
              <span data-word className="inline-block">
                {chips[w] ?? w}
              </span>{" "}
            </Fragment>
          ))}
      </p>
    </section>
  );
}

const RESOURCES: { id: string; name: MessageKey; icon: Icon; status: MessageKey; isFree: boolean }[] = [
  { id: "BED-CARD-03", name: "landing.share.bed3", icon: BedIcon, status: "landing.share.available", isFree: true },
  { id: "BLD-ONEG", name: "landing.share.blood", icon: DropIcon, status: "landing.share.units", isFree: true },
  { id: "VEN-CARD-02", name: "landing.share.vent", icon: WindIcon, status: "landing.share.available", isFree: true },
  { id: "BED-CARD-04", name: "landing.share.bed4", icon: BedIcon, status: "landing.share.inUse", isFree: false },
];
const OFFERED_FIRST = ["BED-CARD-03", "BLD-ONEG", "VEN-CARD-02"];

/** Resource tiles in a dark panel, each with a working Shared switch. On first view the free ones switch on one by one. */
export function ShareSection() {
  const t = useT();
  const ref = useRef<HTMLElement>(null);
  const [shared, setShared] = useState<string[]>(() => (prefersReducedMotion() ? OFFERED_FIRST : []));
  const [shown, setShown] = useState(shared.length);

  useGSAP(
    () => {
      if (prefersReducedMotion()) return;
      const q = gsap.utils.selector(ref);
      const panel = q("[data-panel]")[0];
      gsap.from(panel, { y: 80, scale: 0.94, autoAlpha: 0, duration: 1.2, ease: EASE_OUT, scrollTrigger: { trigger: panel, start: "top 85%", once: true } });
      gsap.from(q("[data-tile]"), { y: 24, autoAlpha: 0, duration: 0.8, stagger: 0.08, ease: EASE_OUT, scrollTrigger: { trigger: panel, start: "top 75%", once: true } });
      ScrollTrigger.create({
        trigger: panel,
        start: "top 60%",
        once: true,
        onEnter: () => OFFERED_FIRST.forEach((id, i) => gsap.delayedCall(0.5 + i * 0.35, () => setShared((s) => (s.includes(id) ? s : [...s, id])))),
      });
    },
    { scope: ref },
  );

  // The offered count rolls to its new value instead of jumping.
  useGSAP(
    () => {
      const o = { n: shown };
      gsap.to(o, { n: shared.length, duration: prefersReducedMotion() ? 0 : 0.4, ease: "power2.out", onUpdate: () => setShown(Math.round(o.n)) });
    },
    { dependencies: [shared.length], scope: ref },
  );

  const handleToggle = (id: string, isOn: boolean) => setShared((s) => (isOn ? [...s, id] : s.filter((x) => x !== id)));

  return (
    <section ref={ref} id="network" aria-labelledby="network-title" className={cx(wrap, "grid scroll-mt-24 items-center gap-10 pb-24 sm:pb-32 lg:grid-cols-[minmax(0,5fr)_minmax(0,6fr)] lg:gap-16")}>
      <div className="flex flex-col gap-4">
        <p className={label}>{t("landing.share.label")}</p>
        <Heading id="network-title">{t("landing.share.title")}</Heading>
        <p className="max-w-md text-[17px] leading-[26px] text-muted-foreground">{t("landing.share.lede")}</p>
      </div>
      <div data-panel className="dark flex flex-col gap-2 rounded-card bg-background p-2 text-foreground sm:p-3">
        <div className="flex items-center justify-between gap-3 px-3 py-2.5">
          <span className="text-section">Cardio B</span>
          <span className="flex items-center gap-1.5 text-chip text-muted-foreground" aria-live="polite">
            <ShareNetworkIcon size={14} aria-hidden />
            {t("landing.share.offered", { n: shown })}
          </span>
        </div>
        <ul className="grid grid-cols-2 gap-2">
          {RESOURCES.map((r) => (
            <li key={r.id} data-tile className="flex min-h-36 flex-col justify-between gap-5 rounded-[20px] border border-border bg-card p-4 sm:min-h-40 sm:gap-6 sm:p-5">
              <div className="flex items-start justify-between gap-3">
                <span className="flex size-9 items-center justify-center rounded-panel bg-subtle">
                  <r.icon size={18} aria-hidden />
                </span>
                <Switch aria-label={t("landing.share.shareLabel", { name: t(r.name) })} isSelected={shared.includes(r.id)} onChange={(on) => handleToggle(r.id, on)} />
              </div>
              <div className="flex flex-col gap-1.5">
                <span className="font-mono text-[11px] text-faint-foreground">{r.id}</span>
                <span className="text-[16px] font-semibold leading-5 sm:text-[19px] sm:leading-6">{t(r.name)}</span>
                <StatusDot tone={r.isFree ? "good" : "attention"} className="text-muted-foreground">
                  {t(r.status)}
                </StatusDot>
              </div>
            </li>
          ))}
        </ul>
      </div>
    </section>
  );
}

const TEMPLATES: { id: string; name: MessageKey; level: MessageKey }[] = [
  { id: "WF-014", name: "landing.wf.t14", level: "landing.wf.critical" },
  { id: "WF-016", name: "landing.wf.t16", level: "landing.wf.critical" },
  { id: "WF-011", name: "landing.wf.t11", level: "landing.wf.high" },
  { id: "WF-009", name: "landing.wf.t09", level: "landing.wf.high" },
  { id: "WF-003", name: "landing.wf.t03", level: "landing.wf.critical" },
  { id: "WF-007", name: "landing.wf.t07", level: "landing.wf.medium" },
  { id: "WF-002", name: "landing.wf.t02", level: "landing.wf.medium" },
  { id: "WF-005", name: "landing.wf.t05", level: "landing.wf.low" },
];

/** A looping row of workflow templates, like butter's template gallery. */
export function WorkflowGallery() {
  const t = useT();
  return (
    <section id="workflows" aria-labelledby="workflows-title" className="flex scroll-mt-24 flex-col items-center gap-5 pb-24 text-center sm:pb-32">
      <p className={label}>{t("landing.wf.label")}</p>
      <Heading id="workflows-title" className="max-w-3xl px-4">
        {t("landing.flow.title")}
      </Heading>
      <p className="max-w-xl px-4 text-[17px] leading-[26px] text-muted-foreground">{t("landing.flow.lede")}</p>
      <div className="mt-6 w-[calc(100%-2rem)] max-w-[1400px] rounded-card bg-subtle py-6 sm:w-[calc(100%-4rem)] sm:py-8">
        <Marquee seconds={55}>
          {(copy) =>
            TEMPLATES.map((w) => (
              <span key={`${copy}-${w.id}`} className="flex h-48 w-60 shrink-0 flex-col justify-between rounded-[20px] border border-border bg-card p-5 text-start shadow-field">
                <span className="flex items-center justify-between">
                  <span className="font-mono text-[12px] text-faint-foreground">{w.id}</span>
                  <FlowArrowIcon size={16} aria-hidden />
                </span>
                <span className="flex flex-col gap-1">
                  <span className="text-[18px] font-semibold leading-6">{t(w.name)}</span>
                  <span className="text-meta text-faint-foreground">{t(w.level)}</span>
                </span>
              </span>
            ))
          }
        </Marquee>
      </div>
    </section>
  );
}

const TRUST: { icon: Icon; title: MessageKey; body: MessageKey; row: MessageKey }[] = [
  { icon: CertificateIcon, title: "landing.trust.tls.title", body: "landing.trust.tls.body", row: "landing.trust.tls.row" },
  { icon: FileTextIcon, title: "landing.trust.audit.title", body: "landing.trust.audit.body", row: "landing.trust.audit.row" },
  { icon: ClockCountdownIcon, title: "landing.trust.share.title", body: "landing.trust.share.body", row: "landing.trust.share.row" },
];

/** Three security mechanisms, signage style: an Ink title bar and the log line the app writes, typing in. */
export function TrustSection() {
  const t = useT();
  const ref = useRef<HTMLElement>(null);
  useGSAP(
    () => {
      if (prefersReducedMotion()) return;
      // Typewriter by clipping, not by rewriting text: React keeps owning the text node, screen readers get the whole line.
      const rows = gsap.utils.toArray<HTMLElement>("[data-log]", ref.current);
      const hidden = isRtl() ? "inset(0 0 0 100%)" : "inset(0 100% 0 0)";
      const tl = gsap.timeline({ scrollTrigger: { trigger: rows[0], start: "top 85%", once: true } });
      rows.forEach((el, i) => {
        const n = el.textContent?.length ?? 20;
        tl.fromTo(el, { clipPath: hidden }, { clipPath: "inset(0 0% 0 0%)", duration: n * 0.025, ease: `steps(${n})` }, i * 0.35);
      });
    },
    { scope: ref },
  );
  return (
    <section ref={ref} id="security" aria-labelledby="security-title" className={cx(wrap, "scroll-mt-24 pb-24 sm:pb-32")}>
      <div className="mb-10 flex max-w-2xl flex-col gap-4">
        <p className={label}>{t("landing.trust.label")}</p>
        <Heading id="security-title">{t("landing.trust.title")}</Heading>
        <p className="text-[17px] leading-[26px] text-muted-foreground">{t("landing.trust.lede")}</p>
      </div>
      <ul className="grid gap-4 lg:grid-cols-3">
        {TRUST.map((m) => (
          <li key={m.title} className="flex flex-col overflow-hidden rounded-card border border-border bg-card">
            <h3 className="flex items-center gap-2.5 bg-foreground px-6 py-4 text-section text-background">
              <m.icon size={18} aria-hidden />
              {t(m.title)}
            </h3>
            <div className="flex flex-1 flex-col justify-between gap-5 p-6">
              <p className="text-body text-muted-foreground">{t(m.body)}</p>
              <p className="flex items-center gap-1.5 rounded-panel bg-muted px-3 py-2.5 font-mono text-[11px] leading-4 text-muted-foreground sm:text-[12px]">
                {/* One line, so the typing reads left to right; longer translations truncate rather than wrap. */}
                <span data-log className="min-w-0 truncate">
                  {t(m.row)}
                </span>
                <span className="h-3.5 w-1.5 shrink-0 bg-foreground animate-caret motion-reduce:hidden" aria-hidden />
              </p>
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}
