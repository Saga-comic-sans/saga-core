import { useRef, useState, useSyncExternalStore } from "react";
import {
  ArrowCounterClockwiseIcon,
  BuildingsIcon,
  ChartLineUpIcon,
  ChatCircleDotsIcon,
  CheckCircleIcon,
  FirstAidKitIcon,
  FlowArrowIcon,
  GearIcon,
  HeartbeatIcon,
  MapTrifoldIcon,
  PlusIcon,
  TrayIcon,
  UsersIcon,
} from "@phosphor-icons/react";
import { LogoMark } from "@/components/brand/logo";
import { Chip, type ChipTone } from "@/components/ui/badges";
import { Button } from "@/components/ui/button";
import { SearchField, Switch } from "@/components/ui/fields";
import { SegmentedControl } from "@/components/ui/tabs";
import { cx } from "@/lib/cx";
import { useT, type MessageKey } from "@/i18n";
import { isLinkDown, stepOf, useRequestDemo, type DemoState } from "../hooks/use-request-demo";
import { arc, byId, HOME, HOSPITALS, type DemoHospital } from "../lib/demo-network";
import { EASE_OUT, gsap, prefersReducedMotion, ScrollTrigger, useGSAP } from "../lib/gsap";
import { LandingMap } from "./landing-map";

const RAIL = [UsersIcon, FirstAidKitIcon, ChartLineUpIcon, MapTrifoldIcon, FlowArrowIcon, ChatCircleDotsIcon, GearIcon];
const FILTERS = ["all", "online", "issues"] as const;
type Filter = (typeof FILTERS)[number];

// Below lg the panels stack under the map, so the map can crop to the northern band where the hospitals are.
const WIDE = "(min-width: 1024px)";
const subscribeWide = (cb: () => void) => {
  const mq = window.matchMedia(WIDE);
  mq.addEventListener("change", cb);
  return () => mq.removeEventListener("change", cb);
};
const getWide = () => window.matchMedia(WIDE).matches;

const dot: Record<DemoHospital["status"], string> = {
  local: "rounded-[3px] bg-primary",
  online: "rounded-full bg-primary",
  syncing: "rounded-full bg-foreground",
  offline: "rounded-full border-[1.5px] border-faint-foreground",
};

/** The dashboard's Network screen as a working demo: search, filter, select a hospital, cut its link, send a request. */
export function NetworkDemo() {
  const t = useT();
  const root = useRef<HTMLDivElement>(null);
  const hasInteracted = useRef(false);
  const story = useRef<gsap.core.Timeline | null>(null);
  const prevCut = useRef<string[]>([]);
  const prevSelected = useRef<string | null>(null);
  const [state, dispatch] = useRequestDemo();
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const isDown = (id: string) => isLinkDown(state, id);
  const isIssue = (h: DemoHospital) => h.status === "syncing" || (h.id !== HOME.id && isDown(h.id));
  const rows = HOSPITALS.filter((h) => (filter === "all" ? true : filter === "online" ? h.status === "online" && !isDown(h.id) : isIssue(h))).filter((h) =>
    `${h.name} ${h.city}`.toLowerCase().includes(query.trim().toLowerCase()),
  );
  const selected = byId(state.selected);
  const step = stepOf(state);
  const isWide = useSyncExternalStore(subscribeWide, getWide, () => true);

  const { contextSafe } = useGSAP(
    () => {
      const q = gsap.utils.selector(root);
      gsap.set(q("[data-packet], [data-ack], [data-reply]"), { autoAlpha: 0 });
      if (prefersReducedMotion()) return;

      // Entrance, once: rows in reading order, links draw from this node, pins pop, the card settles.
      gsap
        .timeline({ delay: 0.35, defaults: { ease: EASE_OUT } })
        .from(q("[data-row]"), { autoAlpha: 0, x: -10, stagger: 0.04, duration: 0.5 })
        .fromTo(
          q("[data-link]:not([stroke-dasharray])"),
          { strokeDasharray: "1 1", strokeDashoffset: 1 },
          { strokeDashoffset: 0, duration: 1, stagger: 0.06, ease: "power2.inOut", clearProps: "strokeDasharray,strokeDashoffset" },
          0.1,
        )
        .fromTo(q("[data-link][stroke-dasharray]"), { autoAlpha: 0 }, { autoAlpha: 1, duration: 0.6, clearProps: "opacity,visibility" }, 0.5)
        .from(q("[data-pin]"), { scale: 0, transformOrigin: "50% 50%", stagger: 0.05, duration: 0.5, ease: "back.out(2.2)" }, 0.3)
        .from(q("[data-card]"), { autoAlpha: 0, y: 16, duration: 0.6 }, 0.7);

      // The guided story plays once when the screen is in view, until the visitor takes over.
      ScrollTrigger.create({ trigger: root.current, start: "top 60%", once: true, onEnter: () => playStory() });
    },
    { scope: root },
  );

  const playStory = contextSafe(() => {
    if (hasInteracted.current) return;
    story.current?.kill();
    story.current = gsap
      .timeline()
      .call(() => dispatch({ type: "reset" }))
      .call(() => dispatch({ type: "select", id: "oran" }))
      .call(() => dispatch({ type: "send" }), [], 0.5)
      .call(() => dispatch({ type: "toggleLink", id: "oran" }), [], 3)
      .call(() => dispatch({ type: "send" }), [], 3.7)
      .call(() => dispatch({ type: "toggleLink", id: "oran" }), [], 5.6);
  });

  const handleTakeOver = () => {
    hasInteracted.current = true;
    story.current?.kill();
  };

  const handleReplay = () => {
    hasInteracted.current = false;
    playStory();
  };

  const arrive = contextSafe(() => dispatch({ type: "arrive" }));

  // Ambient sync traffic on every live link, paused off-screen.
  useGSAP(
    () => {
      if (prefersReducedMotion()) return;
      const dots = gsap.utils.toArray<SVGCircleElement>("[data-traffic]", root.current);
      const loops = dots.map((el) => {
        const path = arc(byId(el.dataset.traffic ?? ""));
        return gsap
          .timeline({ repeat: -1, repeatDelay: gsap.utils.random(1.2, 3.6), delay: gsap.utils.random(0, 2.5) })
          .set(el, { autoAlpha: 0.9 })
          .to(el, { motionPath: { path, start: 1, end: 0 }, duration: gsap.utils.random(1.6, 2.4), ease: "sine.inOut" })
          .to(el, { autoAlpha: 0, duration: 0.2 }, ">-0.2");
      });
      ScrollTrigger.create({ trigger: root.current, start: "top bottom", end: "bottom top", onToggle: (self) => loops.forEach((l) => l.paused(!self.isActive)) });
    },
    { scope: root, dependencies: [state.cut.join()], revertOnUpdate: true },
  );

  // The request itself: travel, queue in the outbox, deliver, acknowledge.
  useGSAP(
    () => {
      const q = gsap.utils.selector(root);
      const [packet, ack, reply, outbox] = [q("[data-packet]"), q("[data-ack]"), q("[data-reply]"), q("[data-outbox]")];
      const d = (s: number) => (prefersReducedMotion() ? 0 : s);
      if (!state.target || state.phase === "idle") {
        gsap.set([packet, ack, reply], { autoAlpha: 0 });
        return;
      }
      const target = byId(state.target);
      const path = arc(target);
      if (state.phase === "sending") {
        gsap.set(packet, { autoAlpha: 1, scale: 1, transformOrigin: "50% 50%", motionPath: { path, start: 0, end: 0 } });
        if (state.isFromOutbox) gsap.fromTo(outbox, { scale: 1.12 }, { scale: 1, duration: d(0.4), ease: "back.out(3)" });
        gsap.to(packet, { motionPath: { path, start: 0, end: 1 }, duration: d(1.2), ease: "power2.inOut", onComplete: arrive });
      } else if (state.phase === "queued") {
        gsap.set(packet, { autoAlpha: 1, scale: 1, transformOrigin: "50% 50%", motionPath: { path, start: 0, end: 0 } });
        gsap
          .timeline()
          .to(packet, { motionPath: { path, start: 0, end: 0.3 }, duration: d(0.45), ease: "power2.out" })
          .to(packet, { motionPath: { path, start: 0.3, end: 0 }, scale: 0.4, autoAlpha: 0, duration: d(0.4), ease: "power2.in" })
          .fromTo(outbox, { scale: 1.15 }, { scale: 1, duration: d(0.45), ease: "back.out(3)" });
      } else {
        gsap.set(packet, { autoAlpha: 0 });
        gsap.set(ack, { attr: { cx: target.x, cy: target.y } });
        gsap.fromTo(ack, { autoAlpha: 1, scale: 0.5 }, { autoAlpha: 0, scale: 1.8, svgOrigin: `${target.x} ${target.y}`, duration: d(0.8), repeat: 1, ease: "power2.out" });
        gsap.fromTo(reply, { autoAlpha: 0.9, motionPath: { path, start: 1, end: 1 } }, { motionPath: { path, start: 1, end: 0 }, autoAlpha: 0, duration: d(0.9), ease: "power1.in" });
        gsap.from(q("[data-status]"), { scale: 0.9, autoAlpha: 0, duration: d(0.3), ease: "back.out(2)" });
      }
    },
    { scope: root, dependencies: [state.phase, state.target, state.isFromOutbox] },
  );

  // Answer selection and outages with motion: ring and card for a new pick, the break marker for a cut link.
  useGSAP(
    () => {
      const q = gsap.utils.selector(root);
      const isFirst = prevSelected.current === null;
      const added = state.cut.filter((c) => !prevCut.current.includes(c));
      prevCut.current = state.cut;
      const changed = prevSelected.current !== state.selected;
      prevSelected.current = state.selected;
      if (prefersReducedMotion() || isFirst) return;
      if (changed) {
        gsap.from(q("[data-ring]"), { scale: 0.3, autoAlpha: 0, transformOrigin: "50% 50%", duration: 0.35, ease: "back.out(2)" });
        gsap.from(q("[data-card-body]"), { autoAlpha: 0, y: 6, duration: 0.25, ease: "power2.out" });
      }
      added.forEach((id) => gsap.from(q(`[data-break="${id}"]`), { scale: 0, transformOrigin: "50% 50%", duration: 0.4, ease: "back.out(2.5)" }));
    },
    { scope: root, dependencies: [state.selected, state.cut.join()] },
  );

  const handleSelect = (id: string) => {
    handleTakeOver();
    dispatch({ type: "select", id });
  };

  return (
    <div ref={root} id="demo" className="scroll-mt-24" onPointerDownCapture={handleTakeOver} onKeyDownCapture={handleTakeOver}>
      <section aria-label={t("landing.demo.label")} className="rounded-card border border-border bg-background p-2.5 shadow-modal md:p-3">
        <div className="flex gap-3">
          <div className="glass glass-specular hidden w-[52px] shrink-0 flex-col items-center gap-2 rounded-full py-4 md:flex" aria-hidden>
            <LogoMark size={22} className="mb-2 text-foreground" />
            {RAIL.map((I, i) => (
              <span key={i} className="relative flex size-9 items-center justify-center rounded-full">
                <I size={19} weight={i === 3 ? "fill" : "regular"} className={i === 3 ? "text-primary" : undefined} />
                {i === 3 ? <span className="absolute -end-[9px] top-1/2 h-5 w-1 -translate-y-1/2 rounded-full bg-primary" /> : null}
              </span>
            ))}
            <span className="mt-1 flex size-8 items-center justify-center rounded-full bg-primary text-primary-foreground">
              <PlusIcon size={15} weight="bold" />
            </span>
          </div>

          <div className="flex min-w-0 flex-1 flex-col gap-3">
            <div className="flex h-10 items-center justify-between gap-3 border-b border-separator px-1 pb-2">
              <span className="text-page-title">{t("landing.app.title")}</span>
              <div className="flex items-center gap-3">
                <span className="hidden h-8 items-center gap-2 rounded-control border border-border bg-card px-2 text-chip shadow-field sm:flex" aria-hidden>
                  <span className="flex size-5 items-center justify-center rounded-[5px] bg-primary text-primary-foreground">
                    <HeartbeatIcon size={12} weight="bold" />
                  </span>
                  Cardiology · CHU Alger
                </span>
                <span className="flex items-center gap-1.5 text-chip">
                  <span className="relative flex size-1.5">
                    <span className="absolute inset-0 animate-sync-pulse rounded-full bg-primary" />
                    <span className="relative size-1.5 rounded-full bg-primary" />
                  </span>
                  {t("landing.app.live")}
                </span>
              </div>
            </div>

            <div className="relative flex flex-col gap-3 lg:block lg:h-[540px]">
              <div className="relative aspect-[11/6] overflow-hidden rounded-[24px] lg:absolute lg:inset-0 lg:aspect-auto">
                <LandingMap viewBox={isWide ? "-380 -20 1480 900" : "40 130 1100 600"} isCompact={!isWide} selected={state.selected} isDown={isDown} onSelect={handleSelect}>
                  <circle data-ack r="20" className="fill-none stroke-primary" strokeWidth="3" />
                  <circle data-reply r="5" className="fill-primary stroke-card" strokeWidth="2" />
                  <circle data-packet r="10" className="fill-primary stroke-card" strokeWidth="3" />
                </LandingMap>
                <span data-outbox className="glass-strong absolute bottom-3 end-3 flex h-8 lg:bottom-auto lg:top-3 items-center gap-2 rounded-full ps-3 pe-1.5 text-chip">
                  <TrayIcon size={14} aria-hidden />
                  {t("landing.story.outbox")}
                  <span className={cx("rounded-full px-2 py-0.5 transition-colors duration-200", state.phase === "queued" ? "bg-foreground text-background" : "bg-subtle text-muted-foreground")}>
                    {state.phase === "queued" ? t("landing.story.queued") : t("landing.story.empty")}
                  </span>
                </span>
              </div>

              <div className="glass-strong flex flex-col gap-2 rounded-[20px] p-3 lg:absolute lg:inset-y-3 lg:start-3 lg:w-[280px]">
                <div className="flex items-center gap-2 px-1">
                  <span className="text-section">{t("landing.app.list")}</span>
                  <span className="rounded-full bg-subtle px-2 text-chip">{HOSPITALS.length}</span>
                </div>
                <SearchField aria-label={t("landing.demo.searchLabel")} placeholder={t("landing.demo.search")} value={query} onChange={setQuery} />
                <SegmentedControl
                  aria-label={t("landing.demo.filter")}
                  size="sm"
                  value={filter}
                  onChange={(v) => setFilter(v as Filter)}
                  items={[
                    { id: "all", label: t("landing.app.all", { n: HOSPITALS.length }) },
                    { id: "online", label: t("landing.app.online", { n: HOSPITALS.filter((h) => h.status === "online" && !isDown(h.id)).length }) },
                    { id: "issues", label: t("landing.app.issues", { n: HOSPITALS.filter(isIssue).length }) },
                  ]}
                />
                <ul className="-mx-1 flex gap-1 overflow-x-auto px-1 pb-1 lg:flex-col lg:overflow-y-auto lg:pb-0">
                  {rows.map((h) => (
                    <li key={h.id} data-row className="shrink-0 lg:shrink">
                      <button
                        type="button"
                        aria-pressed={h.id === state.selected}
                        onClick={() => handleSelect(h.id)}
                        className={cx(
                          "flex w-44 items-center gap-2.5 rounded-panel px-2 py-[7px] text-start outline-none transition-[background-color,box-shadow] duration-150 focus-visible:outline-2 focus-visible:outline-ring lg:w-full",
                          h.id === state.selected ? "bg-card shadow-field" : "hover:bg-card/60",
                        )}
                      >
                        <span className={cx("size-2 shrink-0", h.id !== HOME.id && isDown(h.id) && h.status !== "offline" ? "rounded-full bg-foreground" : dot[h.status])} aria-hidden />
                        <span className="flex min-w-0 flex-1 flex-col">
                          <span className="truncate text-body-strong">{h.name}</span>
                          <span className="truncate font-mono text-[11px] leading-4 text-faint-foreground">{h.id === HOME.id ? `${h.node} · ${t("landing.app.thisHospital")}` : `${h.node} · ${h.meta}`}</span>
                        </span>
                      </button>
                    </li>
                  ))}
                  {rows.length === 0 ? <li className="px-2 py-3 text-meta text-faint-foreground">{t("landing.demo.empty")}</li> : null}
                </ul>
              </div>

              <HospitalCard t={t} h={selected} state={state} isDown={isDown(selected.id)} onToggle={() => dispatch({ type: "toggleLink", id: selected.id })} onSend={() => dispatch({ type: "send" })} />
            </div>
          </div>
        </div>
      </section>

      <div className="mt-5 flex flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="text-body text-muted-foreground">{t("landing.demo.hint")}</p>
          <Button variant="ghost" size="sm" icon={ArrowCounterClockwiseIcon} onPress={handleReplay}>
            {t("landing.demo.replay")}
          </Button>
        </div>
        <ol aria-label={t("landing.demo.steps")} className="grid grid-cols-2 gap-2 lg:grid-cols-4">
          {([1, 2, 3, 4] as const).map((n, i) => (
            <li
              key={n}
              aria-current={step === i ? "step" : undefined}
              className={cx("relative flex flex-col gap-1 overflow-hidden rounded-panel border p-3 ps-4 transition-colors duration-300", step === i ? "border-foreground/20 bg-card" : "border-border")}
            >
              <span className={cx("absolute inset-y-2 start-0 w-1 rounded-full transition-colors duration-300", step === i ? "bg-primary" : "bg-transparent")} aria-hidden />
              <span className="font-mono text-[11px] leading-4 text-faint-foreground">0{n}</span>
              <span className={cx("text-body-strong", step === i ? "text-foreground" : "text-muted-foreground")}>{t(`landing.story.s${n}.title` as MessageKey)}</span>
              <span className="hidden text-meta text-faint-foreground sm:block">{t(`landing.story.s${n}.body` as MessageKey)}</span>
            </li>
          ))}
        </ol>
      </div>
    </div>
  );
}

interface HospitalCardProps {
  t: ReturnType<typeof useT>;
  h: DemoHospital;
  state: DemoState;
  isDown: boolean;
  onToggle: () => void;
  onSend: () => void;
}

function HospitalCard({ t, h, state, isDown, onToggle, onSend }: HospitalCardProps) {
  const status: [ChipTone, MessageKey] =
    h.status === "local" ? ["green", "landing.demo.local"] : h.status === "offline" ? ["outline", "landing.demo.offline"] : isDown ? ["neutral", "landing.story.linkDown"] : h.status === "syncing" ? ["neutral", "landing.app.syncing"] : ["green", "landing.app.statusOnline"];
  const isTarget = state.target === h.id && state.phase !== "idle";
  const isBusy = state.phase === "sending" || state.phase === "queued";
  const requestStatus = state.phase === "accepted" ? t("landing.demo.acceptedBy", { name: h.name }) : state.phase === "queued" ? t("landing.story.queued") : state.isFromOutbox ? t("landing.story.delivered") : t("landing.demo.sending");

  return (
    <div data-card className="glass-strong rounded-[20px] p-3.5 lg:absolute lg:bottom-3 lg:end-3 lg:w-[300px]" aria-live="polite">
      <div data-card-body>
        <div className="flex items-center justify-between gap-2">
          <span className="flex min-w-0 items-center gap-2 text-section">
            <BuildingsIcon size={17} aria-hidden />
            <span className="truncate">{h.name}</span>
          </span>
          <Chip tone={status[0]}>{t(status[1])}</Chip>
        </div>
        <p className="mt-1 font-mono text-[11px] leading-4 text-faint-foreground">{[h.node, h.city, h.meta].filter(Boolean).join(" · ")}</p>
        <div className="mt-3 grid grid-cols-3 gap-2 border-y border-separator py-2.5">
          {([[h.beds, "landing.app.beds"], [h.oneg, "landing.app.oneg"], [h.vent, "landing.app.vent"]] as const).map(([v, k]) => (
            <span key={k} className="flex flex-col">
              <span className="text-[20px] font-semibold leading-7 tabular-nums">{v}</span>
              <span className="text-meta text-faint-foreground">{t(k)}</span>
            </span>
          ))}
        </div>

        {h.id === HOME.id ? (
          <p className="mt-3 text-meta text-muted-foreground">{t("landing.demo.pickOther")}</p>
        ) : (
          <div className="mt-3 flex flex-col gap-3">
            <Switch isSelected={!isDown} isDisabled={h.status === "offline"} onChange={onToggle} className="text-chip">
              <span className="flex flex-col">
                <span>{t("landing.demo.link", { node: h.node })}</span>
                {h.status === "offline" ? <span className="text-meta text-faint-foreground">{t("landing.demo.lastSeen", { ago: h.ago })}</span> : null}
              </span>
            </Switch>
            <span className="flex h-6 items-center">
              {isTarget ? (
                <span data-status>
                  <Chip tone={state.phase === "accepted" ? "green" : "neutral"} icon={state.phase === "accepted" ? <CheckCircleIcon size={13} weight="bold" aria-hidden /> : undefined}>
                    {requestStatus}
                  </Chip>
                </span>
              ) : null}
            </span>
            <Button variant="primary" size="sm" icon={FlowArrowIcon} isDisabled={isBusy} onPress={onSend} className="w-full">
              {isBusy ? t("landing.demo.sending") : t("landing.app.send")}
            </Button>
          </div>
        )}
      </div>
    </div>
  );
}
