import { useEffect, useRef, useState, type MouseEvent } from "react";
import { ArrowRightIcon, DotsThreeVerticalIcon, XIcon } from "@phosphor-icons/react";
import { LogoMark, TILES, type TileKey } from "@/components/brand/logo";
import { IconButton } from "@/components/ui/button";
import { cx } from "@/lib/cx";
import { useLocale, useT } from "@/i18n";
import { LanguageSwitcher } from "@/shared/components/common/language-switcher";
import { EASE_OUT, gsap, prefersReducedMotion, revealHeading, useGSAP } from "../lib/gsap";
import { CtaAnchor, CtaLink } from "./cta-link";
import { NetworkDemo } from "./network-demo";
import { HospitalTicker, RequestBoard, ShareSection, Statement, TrustSection, WorkflowGallery } from "./sections";

export interface LandingPageProps {
  isSignedIn: boolean;
}

const NAV = [
  ["#demo", "landing.nav.demo"],
  ["#network", "landing.nav.network"],
  ["#workflows", "landing.nav.workflows"],
  ["#security", "landing.nav.security"],
] as const;

// Where each tile waits before it locks into the mark (x %, y %, degrees). The local (green) tile lands first, as in the boot loader.
const SCATTER: Record<TileKey, [number, number, number]> = { tl: [-260, -140, -40], tr: [230, -170, 30], br: [260, 120, 60], bl: [-210, 150, -70] };
const ORDER: TileKey[] = ["tr", "tl", "br", "bl"];
const POS: Record<TileKey, string> = { tl: "left-0 top-0", tr: "right-0 top-0", br: "right-0 bottom-0", bl: "left-0 bottom-0" };

/** The SAGA mark as four separate tiles, so they can fly in and lock together. Physical sides on purpose: a logo never mirrors. */
function MarkTiles({ className }: { className?: string }) {
  return (
    <div data-mark className={cx("relative", className)} aria-hidden>
      {ORDER.map((k) => (
        <svg key={k} data-tile={k} viewBox="0 0 44 44" className={cx("absolute size-[44%] overflow-visible", POS[k])}>
          <path d={TILES[k].d} className={k === "tr" ? "fill-primary" : "fill-foreground"} />
        </svg>
      ))}
    </div>
  );
}

const flyIn = (tiles: Element[]) =>
  gsap.from(tiles, {
    xPercent: (i: number) => SCATTER[ORDER[i]][0],
    yPercent: (i: number) => SCATTER[ORDER[i]][1],
    rotation: (i: number) => SCATTER[ORDER[i]][2],
    autoAlpha: 0,
    stagger: 0.12,
    ease: EASE_OUT,
  });

const arrow = <ArrowRightIcon size={16} weight="bold" className="rtl:-scale-x-100" aria-hidden />;

export function LandingPage({ isSignedIn }: LandingPageProps) {
  const t = useT();
  const locale = useLocale((s) => s.locale);
  const root = useRef<HTMLDivElement>(null);
  const [isFloating, setIsFloating] = useState(false);
  const [isPastHero, setIsPastHero] = useState(false);
  const [isMenuOpen, setIsMenuOpen] = useState(false);
  const isCollapsed = isPastHero && !isMenuOpen;
  const primary = isSignedIn ? { to: "/patients" as const, label: t("landing.cta.open") } : { to: "/login" as const, label: t("landing.cta.signIn") };

  // Nav state follows scroll: glass once content slides under it, links fold away once the hero is gone.
  // A plain listener, not ScrollTrigger: ScrollTrigger clamps an end to max scroll and toggles off at the very bottom.
  useEffect(() => {
    const hero = root.current?.querySelector("[data-hero]");
    const handleScroll = () => {
      const isPast = !!hero && hero.getBoundingClientRect().bottom < window.innerHeight * 0.2;
      setIsFloating(window.scrollY > 8);
      setIsPastHero(isPast);
      if (!isPast) setIsMenuOpen(false);
    };
    handleScroll();
    window.addEventListener("scroll", handleScroll, { passive: true });
    return () => window.removeEventListener("scroll", handleScroll);
  }, []);

  useGSAP(
    () => {
      if (prefersReducedMotion()) return;
      const q = gsap.utils.selector(root);

      // Hero: the tiles fly in and lock into the mark, the headline resolves, the rest follows.
      const heroTiles = q("[data-hero] [data-tile]");
      gsap
        .timeline({ defaults: { ease: EASE_OUT } })
        .add(flyIn(heroTiles).duration(1.4), 0.1)
        .from(q("[data-hero-sub] > *"), { autoAlpha: 0, y: 14, duration: 0.8, stagger: 0.08 }, 1);
      const split = revealHeading(q("[data-hero-title]")[0], { onLoad: true, delay: 0.55 });

      // At rest the mark leans toward a fine pointer, like an object on a desk.
      const mark = q("[data-hero] [data-mark]")[0];
      const hero = root.current?.querySelector<HTMLElement>("[data-hero]");
      let off = () => {};
      if (mark && hero && window.matchMedia("(pointer: fine)").matches) {
        const rx = gsap.quickTo(mark, "rotationX", { duration: 0.8, ease: "power3.out" });
        const ry = gsap.quickTo(mark, "rotationY", { duration: 0.8, ease: "power3.out" });
        const onMove = (e: PointerEvent) => {
          const r = hero.getBoundingClientRect();
          ry(((e.clientX - r.left) / r.width - 0.5) * 36);
          rx(-((e.clientY - r.top) / r.height - 0.5) * 28);
        };
        const onLeave = () => {
          rx(0);
          ry(0);
        };
        hero.addEventListener("pointermove", onMove);
        hero.addEventListener("pointerleave", onLeave);
        off = () => {
          hero.removeEventListener("pointermove", onMove);
          hero.removeEventListener("pointerleave", onLeave);
        };
      }

      // The live demo settles into place as it scrolls up.
      const frame = q("[data-demo-frame]")[0];
      gsap.fromTo(frame, { scale: 0.92, y: 40 }, { scale: 1, y: 0, ease: "none", scrollTrigger: { trigger: frame, start: "top 95%", end: "top 35%", scrub: 0.6 } });
      const demoSplit = revealHeading(q("[data-demo-title]")[0]);

      // Footer: the tiles gather into the mark as the page ends (scroll-linked, so it reverses on the way back up).
      const footTiles = q("[data-foot] [data-tile]");
      gsap
        .timeline({ scrollTrigger: { trigger: "[data-foot]", start: "top 90%", end: "top 30%", scrub: 0.8 } })
        .add(flyIn(footTiles).duration(1));
      const footSplit = revealHeading(q("[data-foot-title]")[0]);

      return () => {
        off();
        split?.revert();
        demoSplit?.revert();
        footSplit?.revert();
      };
    },
    { scope: root, dependencies: [locale], revertOnUpdate: true },
  );

  // In-page links glide to their section (spatial continuity); reduced motion jumps. The hash still updates for back/forward.
  const handleAnchor = (e: MouseEvent<HTMLDivElement>) => {
    const a = (e.target as HTMLElement).closest<HTMLAnchorElement>('a[href^="#"]');
    const el = a ? document.querySelector(a.hash) : null;
    if (!a || !el || a.hash === "#main") return;
    e.preventDefault();
    el.scrollIntoView({ behavior: prefersReducedMotion() ? "auto" : "smooth" });
    history.pushState(null, "", a.hash);
    setIsMenuOpen(false);
  };

  const pill = cx("flex h-12 items-center rounded-full border transition-[background-color,border-color,box-shadow] duration-300", isFloating ? "glass" : "border-transparent bg-subtle");

  return (
    <div ref={root} onClick={handleAnchor} className="min-h-dvh overflow-x-clip bg-background">
      <a href="#main" className="sr-only z-50 rounded-control bg-foreground px-3 py-2 text-body-strong text-background focus:not-sr-only focus:fixed focus:start-3 focus:top-3">
        {t("landing.nav.skip")}
      </a>

      <header className="pointer-events-none fixed inset-x-0 top-0 z-30 flex items-start justify-between gap-3 px-3 pt-3 sm:px-6 sm:pt-5">
        <div className={cx(pill, "pointer-events-auto gap-1 pe-1.5 ps-4")}>
          <a href="#top" aria-label="SAGA" className="me-2 rounded-control outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring">
            <LogoMark size={24} />
          </a>
          <nav
            aria-label={t("landing.nav.label")}
            inert={isCollapsed}
            className={cx(
              "hidden overflow-hidden transition-[grid-template-columns,opacity] duration-500 ease-[cubic-bezier(0.16,1,0.3,1)] md:grid",
              isCollapsed ? "grid-cols-[0fr] opacity-0" : "grid-cols-[1fr] opacity-100",
            )}
          >
            <div className="flex min-w-0 items-center">
              {NAV.map(([href, key]) => (
                <a key={href} href={href} className="whitespace-nowrap rounded-full px-3 py-1.5 text-body text-muted-foreground outline-none transition-colors duration-150 hover:bg-card hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring">
                  {t(key)}
                </a>
              ))}
            </div>
          </nav>
          {isPastHero ? (
            <IconButton
              icon={isMenuOpen ? XIcon : DotsThreeVerticalIcon}
              aria-label={t(isMenuOpen ? "landing.nav.less" : "landing.nav.more")}
              aria-expanded={isMenuOpen}
              onPress={() => setIsMenuOpen((o) => !o)}
              size="sm"
              variant="glass"
              className="hidden rounded-full md:inline-flex"
            />
          ) : null}
        </div>
        <div className={cx(pill, "pointer-events-auto gap-1 px-1.5")}>
          <LanguageSwitcher />
          {isSignedIn ? null : (
            <CtaLink to="/join" variant="ghost" className="hidden rounded-full sm:inline-flex">
              {t("landing.cta.join")}
            </CtaLink>
          )}
          <CtaLink to={primary.to} className="rounded-full">
            {primary.label}
            {arrow}
          </CtaLink>
        </div>
      </header>

      <main id="main" tabIndex={-1} className="outline-none">
        <section id="top" data-hero aria-labelledby="hero-title" className="mx-auto flex max-w-6xl flex-col items-center px-4 pb-20 pt-28 text-center sm:px-6 sm:pb-28 sm:pt-36">
          <div className="flex h-48 items-center [perspective:800px] sm:h-60">
            <MarkTiles className="size-32 sm:size-40" />
          </div>
          <h1 key={locale} id="hero-title" data-hero-title className="mt-6 max-w-5xl text-balance text-[40px] font-semibold leading-[44px] tracking-[-0.035em] sm:text-[72px] sm:leading-[76px] lg:text-[84px] lg:leading-[88px]">
            {t("landing.hero.title")}
          </h1>
          <div data-hero-sub className="mt-7 flex flex-col items-center gap-7">
            <p className="max-w-2xl text-pretty text-[18px] leading-7 text-muted-foreground">{t("landing.hero.lede")}</p>
            <div className="flex w-full flex-col items-stretch gap-3 sm:w-auto sm:flex-row sm:items-center">
              <CtaLink to={primary.to} size="lg">
                {primary.label}
                {arrow}
              </CtaLink>
              {isSignedIn ? null : (
                <CtaLink to="/register" variant="outline" size="lg">
                  {t("landing.cta.register")}
                </CtaLink>
              )}
              <CtaAnchor href="#demo" size="lg">
                {t("landing.cta.story")}
              </CtaAnchor>
            </div>
          </div>
        </section>

        <HospitalTicker />
        <RequestBoard />
        <Statement />

        <section id="demo" aria-labelledby="demo-title" className="mx-auto max-w-6xl scroll-mt-24 px-4 pb-24 sm:px-6 sm:pb-32">
          <h2 key={locale} id="demo-title" data-demo-title className="mx-auto mb-10 max-w-3xl text-balance text-center text-[32px] font-semibold leading-[38px] tracking-[-0.03em] sm:text-[52px] sm:leading-[58px]">
            {t("landing.demo.title")}
          </h2>
          <div data-demo-frame className="origin-top">
            <NetworkDemo />
          </div>
        </section>

        <ShareSection />
        <WorkflowGallery />
        <TrustSection />
      </main>

      <footer data-foot className="bg-subtle">
        <div className="mx-auto flex max-w-6xl flex-col items-center gap-8 px-4 pb-10 pt-24 text-center sm:px-6 sm:pt-32">
          <MarkTiles className="size-20 sm:size-24" />
          <h2 key={locale} data-foot-title className="max-w-3xl text-balance text-[36px] font-semibold leading-[42px] tracking-[-0.035em] sm:text-[64px] sm:leading-[70px]">
            {t("landing.close.title")}
          </h2>
          <p className="max-w-xl text-[17px] leading-[26px] text-muted-foreground">{t("landing.close.body")}</p>
          <div className="flex w-full flex-col items-stretch gap-2 sm:w-auto sm:flex-row sm:flex-wrap sm:justify-center">
            {isSignedIn ? null : (
              <>
                <CtaLink to="/join" variant="outline" size="lg">
                  {t("landing.cta.join")}
                </CtaLink>
                <CtaLink to="/register" variant="outline" size="lg">
                  {t("landing.cta.register")}
                </CtaLink>
              </>
            )}
            <CtaLink to={primary.to} size="lg" className="max-sm:order-first">
              {primary.label}
              {arrow}
            </CtaLink>
          </div>
          <div className="mt-16 flex w-full flex-wrap items-center justify-between gap-3 border-t border-border pt-6 text-meta text-faint-foreground">
            <span className="flex items-center gap-2">
              <LogoMark size={16} className="text-foreground" />
              {t("landing.footer.tagline")}
            </span>
            <span>{t("landing.footer.event")}</span>
          </div>
        </div>
      </footer>
    </div>
  );
}
