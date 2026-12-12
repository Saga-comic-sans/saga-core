import gsap from "gsap";
import { ScrollTrigger } from "gsap/ScrollTrigger";
import { MotionPathPlugin } from "gsap/MotionPathPlugin";
import { SplitText } from "gsap/SplitText";
import { useGSAP } from "@gsap/react";

// Registered once for the landing chunk; the router code-splits this route, so GSAP never loads in the app shell.
gsap.registerPlugin(useGSAP, ScrollTrigger, MotionPathPlugin, SplitText);

/** Matches the motion tokens in src/styles/motion.css. */
export const EASE_OUT = "expo.out";
export const EASE_IN_OUT = "power3.inOut";
export const REDUCED = "(prefers-reduced-motion: reduce)";
export const FULL = "(prefers-reduced-motion: no-preference)";

export const prefersReducedMotion = (): boolean => typeof window !== "undefined" && window.matchMedia(REDUCED).matches;
export const isRtl = (): boolean => typeof document !== "undefined" && document.documentElement.dir === "rtl";

/** The page's signature: a heading resolves word by word from blur and faint to Ink, once, as it enters. Returns the split to revert. */
export function revealHeading(el: Element | null, opts: { delay?: number; onLoad?: boolean } = {}): SplitText | null {
  if (!el) return null;
  const split = SplitText.create(el, { type: "words" });
  gsap.fromTo(
    split.words,
    { autoAlpha: 0.08, filter: "blur(12px)", yPercent: 35 },
    {
      autoAlpha: 1,
      filter: "blur(0px)",
      yPercent: 0,
      duration: 1.1,
      ease: EASE_OUT,
      stagger: 0.06,
      delay: opts.delay ?? 0,
      clearProps: "filter",
      scrollTrigger: opts.onLoad ? undefined : { trigger: el, start: "top 85%", once: true },
    },
  );
  return split;
}

/** An endless row: the track holds the list twice and slides half its width. Eases to a stop on hover and focus. */
export function marquee(root: HTMLElement, track: HTMLElement, seconds: number): () => void {
  const tween = gsap.to(track, { xPercent: isRtl() ? 50 : -50, duration: seconds, ease: "none", repeat: -1 });
  const slow = (to: number) => gsap.to(tween, { timeScale: to, duration: 0.6, ease: "power2.out", overwrite: true });
  const stop = () => slow(0);
  const go = () => slow(1);
  root.addEventListener("pointerenter", stop);
  root.addEventListener("pointerleave", go);
  root.addEventListener("focusin", stop);
  root.addEventListener("focusout", go);
  // Paused off-screen: no work for rows nobody sees.
  const st = ScrollTrigger.create({ trigger: root, start: "top bottom", end: "bottom top", onToggle: (s) => tween.paused(!s.isActive) });
  return () => {
    root.removeEventListener("pointerenter", stop);
    root.removeEventListener("pointerleave", go);
    root.removeEventListener("focusin", stop);
    root.removeEventListener("focusout", go);
    st.kill();
  };
}

export { gsap, ScrollTrigger, SplitText, useGSAP };
