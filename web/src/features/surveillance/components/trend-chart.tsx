import { dayShort, time } from "@/lib/format";
import { cx } from "@/lib/cx";
import type { SignalLevel, SignalPoint } from "../types";

const W = 280;
const H = 88;

export interface TrendChartProps {
  points: SignalPoint[];
  level: SignalLevel;
  label: string;
}

/**
 * Admissions per 24 h window as bars, with the detector's alert threshold as a dashed line. The last
 * window is the one evaluated: Ink, or red when it is an alert (clinical risk). Every bar has a
 * native tooltip with its value (DESIGN.md §11).
 */
export function TrendChart({ points, level, label }: TrendChartProps) {
  const top = Math.max(4, ...points.map((p) => Math.max(p.admissions, p.threshold ?? 0))) * 1.15;
  const step = W / points.length;
  const y = (v: number) => H - (v / top) * H;
  const threshold = points
    .map((p, i) => (p.threshold === undefined ? null : `${(i * step + step / 2).toFixed(1)},${y(p.threshold).toFixed(1)}`))
    .filter((p): p is string => p !== null)
    .join(" ");
  const last = points.length - 1;

  return (
    <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img" aria-label={label} className="h-[88px] w-full overflow-visible">
      <line x1={0} x2={W} y1={H} y2={H} className="stroke-border" strokeWidth={1} vectorEffect="non-scaling-stroke" />
      {points.map((p, i) => {
        const h = Math.max(H - y(p.admissions), p.admissions > 0 ? 1.5 : 0);
        return (
          <rect
            key={p.end}
            x={i * step + step * 0.2}
            y={H - h}
            width={step * 0.6}
            height={h}
            rx={1.5}
            className={cx(i !== last ? "fill-input" : level === "alert" ? "fill-alert" : "fill-foreground")}
          >
            <title>{`${dayShort(p.end)} ${time(p.end)} · ${p.admissions}`}</title>
          </rect>
        );
      })}
      {threshold && (
        <polyline points={threshold} fill="none" className="stroke-faint-foreground" strokeWidth={1.25} strokeDasharray="4 3" vectorEffect="non-scaling-stroke" />
      )}
    </svg>
  );
}
