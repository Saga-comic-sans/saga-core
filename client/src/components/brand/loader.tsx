import { useEffect, useState } from "react";
import { motion, useReducedMotion, type Transition } from "motion/react";
import { cx } from "@/lib/cx";
import { TILES, WORD_PATH, type TileKey } from "./logo";

/* ---------------------------------------------------------------------------
 * Both loaders replay the Figma prototypes on the "logo animation" page with
 * their exact geometry and timings.
 * ------------------------------------------------------------------------- */

const ORDER: TileKey[] = ["tl", "tr", "br", "bl"];
const INK = "var(--foreground)";
const GREEN = "var(--primary)";

/* ----- SAGA / Loader (Figma 368:121) -----------------------------------------
 * The local node travels clockwise around the mark: each step the green tile
 * pops 4 units outward on its diagonal. 0.12 s hold, 0.28 s ease (.65,0,.35,1). */

const LOOP: TileKey[] = ["tr", "br", "bl", "tl"];
const POP: Record<TileKey, [number, number]> = { tl: [-4, -4], tr: [4, -4], br: [4, 4], bl: [-4, 4] };

export function MarkSpinner({ size = 32, className, label = "Loading" }: { size?: number; className?: string; label?: string }) {
  const reduce = useReducedMotion();
  const [step, setStep] = useState(0);
  useEffect(() => {
    if (reduce) return;
    const id = setInterval(() => setStep((s) => (s + 1) % 4), 400);
    return () => clearInterval(id);
  }, [reduce]);
  const active = LOOP[step];
  const t: Transition = { duration: 0.28, delay: 0.12, ease: [0.65, 0, 0.35, 1] };
  return (
    <svg width={size} height={size} viewBox="-6 -6 112 112" role="status" aria-label={label} className={cx("shrink-0 overflow-visible", className)}>
      {ORDER.map((k) => {
        const on = k === active;
        const [dx, dy] = POP[k];
        return (
          <motion.g key={k} animate={{ x: on ? dx * 1.04 : 0, y: on ? dy * 1.04 : 0 }} transition={t}>
            <g transform={`translate(${TILES[k].x} ${TILES[k].y})`}>
              <path d={TILES[k].d} fill={INK} />
              <motion.path d={TILES[k].d} fill={GREEN} initial={false} animate={{ opacity: on ? 1 : 0 }} transition={t} />
            </g>
          </motion.g>
        );
      })}
    </svg>
  );
}

/* ----- SAGA / Logo animation (Figma 368:90) ----------------------------------
 * Scatter → Assemble → Local node → Logo → Compact → Sync → Scatter.
 * Coordinates are the Figma frame's, in units of the 192 px mark (here 100). */

type Step = "scatter" | "assemble" | "local" | "logo" | "compact" | "sync";
const STEPS: Step[] = ["scatter", "assemble", "local", "logo", "compact", "sync"];

/** Transition used to ENTER each step, and the hold before leaving it. */
const ENTER: Record<Step, Transition> = {
  scatter: { duration: 0.45, ease: [0.7, 0, 0.84, 0] },
  assemble: { type: "spring", stiffness: 100, damping: 15, mass: 1 }, // Figma "Gentle"
  local: { duration: 0.3, ease: "easeOut" },
  logo: { duration: 0.7, ease: [0.16, 1, 0.3, 1] },
  compact: { duration: 0.5, ease: [0.65, 0, 0.35, 1] },
  sync: { duration: 0.55, ease: "backInOut" },
};
const HOLD: Record<Step, number> = { scatter: 0.3, assemble: 0.05, local: 0.15, logo: 1.8, compact: 0.1, sync: 0.35 };
const ENTER_MS: Record<Step, number> = { scatter: 450, assemble: 800, local: 300, logo: 700, compact: 500, sync: 550 };

// Scatter: tiles at half size, pushed 72/192 of the mark outward on their diagonal, invisible.
const SCATTER: Record<TileKey, [number, number]> = { tl: [-37.5, -37.5], tr: [37.5, -37.5], br: [37.5, 37.5], bl: [-37.5, 37.5] };

// Logo lockup geometry from the Figma frame (mark 192 px → 100 units).
const U = 100 / 192;
const LOCKUP_W = 697.85 * U; // mark left edge in "Logo" to wordmark right edge
const MARK_CENTERED_X = 252.92 * U;
const WORD_X = 265.04 * U;
const WORD_W = 432.81 * U;
const WORD_Y = 40.82 * U;
const WORD_H = 140.01 * U;

export function LogoAnimation({ width = 280, loop = true, className }: { width?: number; loop?: boolean; className?: string }) {
  const reduce = useReducedMotion();
  const [i, setI] = useState(reduce ? 3 : 0);
  const step = STEPS[i];

  useEffect(() => {
    if (reduce) return;
    if (!loop && step === "logo") return; // play once: settle on the full logo
    const ms = (step === "scatter" && i === 0 ? 0 : ENTER_MS[step]) + HOLD[step] * 1000;
    const id = setTimeout(() => setI((n) => (n + 1) % STEPS.length), ms);
    return () => clearTimeout(id);
  }, [i, step, loop, reduce]);

  const scale = width / LOCKUP_W;
  const assembled = step !== "scatter";
  const green = step === "local" || step === "logo" || step === "compact" || step === "sync";
  const wordOpen = step === "logo";
  const t = ENTER[step];

  return (
    <div className={cx("relative", className)} style={{ width, height: 100 * scale }} role="img" aria-label="SAGA">
      <motion.div
        className="absolute top-0"
        style={{ width: 100 * scale, height: 100 * scale }}
        initial={false}
        animate={{ x: (wordOpen ? 0 : MARK_CENTERED_X) * scale, rotate: step === "sync" ? 90 : 0 }}
        transition={t}
      >
        <svg width="100%" height="100%" viewBox="0 0 100 100" className="overflow-visible">
          {ORDER.map((k) => (
            <motion.g
              key={k}
              style={{ transformBox: "fill-box", transformOrigin: "center" }}
              initial={reduce ? false : { x: SCATTER[k][0], y: SCATTER[k][1], scale: 0.5, opacity: 0 }}
              animate={assembled ? { x: 0, y: 0, scale: 1, opacity: 1 } : { x: SCATTER[k][0], y: SCATTER[k][1], scale: 0.5, opacity: 0 }}
              transition={t}
            >
              <g transform={`translate(${TILES[k].x} ${TILES[k].y})`}>
                <path d={TILES[k].d} fill={INK} />
                {k === "tr" && <motion.path d={TILES[k].d} fill={GREEN} initial={false} animate={{ opacity: green ? 1 : 0 }} transition={t} />}
              </g>
            </motion.g>
          ))}
        </svg>
      </motion.div>
      <motion.div
        className="absolute overflow-hidden"
        style={{ top: WORD_Y * scale, height: WORD_H * scale, left: 0 }}
        initial={false}
        animate={{ x: (wordOpen ? WORD_X : MARK_CENTERED_X + 100 * U * 1.4) * scale, width: (wordOpen ? WORD_W : 0) * scale, opacity: wordOpen ? 1 : 0 }}
        transition={t}
      >
        <motion.svg
          viewBox="3.92 -54.6 218.86 70.8"
          style={{ width: WORD_W * scale, height: WORD_H * scale, display: "block" }}
          initial={false}
          animate={{ x: wordOpen ? 0 : -64 * U * scale, opacity: wordOpen ? 1 : 0 }}
          transition={t}
        >
          <WordPath />
        </motion.svg>
      </motion.div>
    </div>
  );
}

function WordPath() {
  return <path d={WORD_PATH} fill="currentColor" />;
}

/** Full-screen boot loader: the Figma logo animation on Snow, with boot steps. */
const BOOT = ["Starting node-03", "Opening the local database", "Joining the hospital network", "Syncing with 6 hospitals"];

export function SplashScreen({ message }: { message?: string }) {
  const [n, setN] = useState(0);
  useEffect(() => {
    if (message) return;
    const id = setInterval(() => setN((s) => Math.min(s + 1, BOOT.length - 1)), 650);
    return () => clearInterval(id);
  }, [message]);
  return (
    <div className="fixed inset-0 z-[100] flex flex-col items-center justify-center gap-10 bg-muted text-foreground animate-fade-in">
      <LogoAnimation width={300} />
      <p className="h-4 text-meta text-faint-foreground" aria-live="polite">
        {message ?? BOOT[n]}…
      </p>
    </div>
  );
}

/** Centred loader for route-level waits (Figma "SAGA / Loader"). */
export function PageLoader({ label = "Loading" }: { label?: string }) {
  return (
    <div className="flex min-h-[50vh] flex-col items-center justify-center gap-4">
      <MarkSpinner size={44} label={label} />
      <span className="text-meta text-faint-foreground">{label}…</span>
    </div>
  );
}
