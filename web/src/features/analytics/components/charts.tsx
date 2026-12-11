import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { cx } from "@/lib/cx";

/* Lightweight SVG charts on SAGA tokens (DESIGN.md §9): one green highlight per
   chart, neutral context, one y-axis, value labels or tooltips on green marks. */

function useWidth<T extends HTMLElement>() {
  const ref = useRef<T>(null);
  const [w, setW] = useState(0);
  useEffect(() => {
    if (!ref.current) return;
    const ro = new ResizeObserver(([e]) => setW(e.contentRect.width));
    ro.observe(ref.current);
    return () => ro.disconnect();
  }, []);
  return [ref, w] as const;
}

function Tip({ x, y, children, flip }: { x: number; y: number; children: ReactNode; flip?: boolean }) {
  return (
    <div
      role="tooltip"
      className="pointer-events-none absolute z-10 min-w-40 rounded-[10px] border border-border bg-popover px-3 py-2.5 shadow-modal animate-fade-in"
      style={{ left: x, top: y, transform: flip ? "translateX(calc(-100% - 14px))" : "translateX(14px)" }}
    >
      {children}
    </div>
  );
}

export function TipRow({ swatch, label, value }: { swatch: ReactNode; label: string; value: ReactNode }) {
  return (
    <div className="flex items-center gap-2 text-meta">
      {swatch}
      <span className="flex-1 text-muted-foreground">{label}</span>
      <span className="text-body-strong text-foreground">{value}</span>
    </div>
  );
}

export const Swatch = ({ className }: { className: string }) => <span className={cx("size-2.5 shrink-0 rounded-[2px]", className)} />;

/** Grouped monthly bars: this year (Ink, current period green) beside last year (Mist). */
export function MonthlyBars({ data, height = 220, highlight, year }: { data: { month: string; thisYear: number; lastYear: number }[]; height?: number; highlight: number; year: number }) {
  const [ref, w] = useWidth<HTMLDivElement>();
  const [hover, setHover] = useState<number | null>(null);
  const max = Math.ceil(Math.max(...data.flatMap((d) => [d.thisYear, d.lastYear])) / 40) * 40 || 40;
  const gut = 32, base = height - 26, top = 8, slot = (w - gut) / data.length, bw = Math.max(6, Math.min(16, slot / 3.4));
  const y = (v: number) => base - (v / max) * (base - top);
  const ticks = [0, max / 4, max / 2, (max * 3) / 4, max].map(Math.round);
  return (
    <div ref={ref} className="relative" style={{ height }} onMouseLeave={() => setHover(null)}>
      {w > 0 && (
        <svg width={w} height={height} role="img" aria-label="Admissions per month, this year against last year">
          {ticks.map((t) => (
            <g key={t}>
              <line x1={gut} x2={w} y1={y(t)} y2={y(t)} stroke="var(--separator)" />
              <text x={gut - 8} y={y(t) + 4} textAnchor="end" className="fill-faint-foreground text-[11px]">{t}</text>
            </g>
          ))}
          {data.map((d, i) => {
            const cx0 = gut + slot * i + slot / 2;
            const active = hover === i;
            return (
              <g key={d.month} onMouseEnter={() => setHover(i)}>
                <rect x={gut + slot * i} y={top} width={slot} height={base - top} fill={active ? "var(--muted)" : "transparent"} rx={8} />
                <rect x={cx0 - bw - 1} y={y(d.lastYear)} width={bw} height={base - y(d.lastYear)} rx={3} fill="var(--input)" className="grow-bar" style={{ "--i": i } as CSSProperties} />
                <rect x={cx0 + 1} y={y(d.thisYear)} width={bw} height={base - y(d.thisYear)} rx={3} fill={i === highlight ? "var(--primary)" : "var(--foreground)"} className="grow-bar" style={{ "--i": i + 0.5 } as CSSProperties} />
                {i === highlight && <text x={cx0 + 1 + bw / 2} y={y(d.thisYear) - 6} textAnchor="middle" className="fill-foreground text-[11px] font-medium animate-fade-in [animation-delay:700ms]">{d.thisYear}</text>}
                <text x={cx0} y={base + 18} textAnchor="middle" className={cx("text-[11px]", active ? "fill-foreground" : "fill-faint-foreground")}>{d.month}</text>
              </g>
            );
          })}
        </svg>
      )}
      {hover !== null && (
        <Tip x={gut + slot * hover + slot / 2} y={top} flip={hover > data.length - 4}>
          <div className="mb-1.5 text-chip text-faint-foreground">{data[hover].month} {year}</div>
          <TipRow swatch={<Swatch className={hover === highlight ? "bg-primary" : "bg-foreground"} />} label={String(year)} value={data[hover].thisYear} />
          <TipRow swatch={<Swatch className="bg-input" />} label="2025" value={data[hover].lastYear} />
          <div className="mt-1.5 text-meta text-faint-foreground">{data[hover].thisYear >= data[hover].lastYear ? "+" : ""}{Math.round(((data[hover].thisYear - data[hover].lastYear) / data[hover].lastYear) * 100)}% vs 2025</div>
        </Tip>
      )}
    </div>
  );
}

/** Vertical histogram with a highlighted (most common) bin. */
export function Histogram({ data, highlight, height = 200, label, stayLabel = "Stays" }: { data: { bin: string; count: number }[]; highlight: number; height?: number; label: string; stayLabel?: string }) {
  const [ref, w] = useWidth<HTMLDivElement>();
  const [hover, setHover] = useState<number | null>(null);
  const max = Math.ceil(Math.max(...data.map((d) => d.count)) / 50) * 50 || 50;
  const gut = 30, base = height - 24, top = 18, slot = (w - gut) / data.length;
  const y = (v: number) => base - (v / max) * (base - top);
  return (
    <div ref={ref} className="relative" style={{ height }} onMouseLeave={() => setHover(null)}>
      {w > 0 && (
        <svg width={w} height={height} role="img" aria-label={label}>
          {[0, max / 2, max].map((t) => (
            <g key={t}>
              <line x1={gut} x2={w} y1={y(t)} y2={y(t)} stroke="var(--separator)" />
              <text x={gut - 8} y={y(t) + 4} textAnchor="end" className="fill-faint-foreground text-[11px]">{t}</text>
            </g>
          ))}
          {data.map((d, i) => (
            <g key={d.bin} onMouseEnter={() => setHover(i)}>
              <rect x={gut + i * slot + 2} y={y(d.count)} width={slot - 4} height={base - y(d.count)} rx={4} fill={i === highlight ? "var(--primary)" : hover === i ? "var(--faint-foreground)" : "var(--input)"} className="grow-bar transition-[fill]" style={{ "--i": i } as CSSProperties} />
              <text x={gut + i * slot + slot / 2} y={base + 16} textAnchor="middle" className="fill-faint-foreground text-[10px]">{d.bin}</text>
            </g>
          ))}
          <text x={gut + highlight * slot + slot / 2} y={y(data[highlight].count) - 6} textAnchor="middle" className="fill-foreground text-[11px] font-medium animate-fade-in [animation-delay:600ms]">{data[highlight].bin} d</text>
        </svg>
      )}
      {hover !== null && (
        <Tip x={gut + hover * slot + slot / 2} y={top} flip={hover > data.length - 4}>
          <div className="mb-1 text-chip text-faint-foreground">{data[hover].bin} day{data[hover].bin === "1" ? "" : "s"}</div>
          <TipRow swatch={<Swatch className={hover === highlight ? "bg-primary" : "bg-input"} />} label={stayLabel} value={data[hover].count} />
        </Tip>
      )}
    </div>
  );
}

/** Horizontal level bars (bed occupancy by ward). ≥ 90 % is a clinical risk and turns red. */
export function LevelBars({ rows }: { rows: { label: string; used: number; total: number }[] }) {
  return (
    <ul className="flex flex-col gap-4">
      {rows.map((r, i) => {
        const pct = Math.round((r.used / r.total) * 100);
        const full = pct >= 90;
        return (
          <li key={r.label} className="grid grid-cols-[96px_1fr_52px_44px] items-center gap-3" title={`${r.label}: ${r.used} of ${r.total} beds`}>
            <span className="truncate text-body">{r.label}</span>
            <span className="h-2 overflow-hidden rounded-full bg-subtle">
              <span className={cx("grow-row block h-full rounded-full transition-[width] duration-700 ease-out", full ? "bg-alert" : "bg-foreground")} style={{ width: `${pct}%`, "--i": i } as CSSProperties} />
            </span>
            <span className="text-right text-mono text-muted-foreground">{r.used}/{r.total}</span>
            <span className={cx("text-right text-body-strong tabular-nums", full && "text-alert")}>{pct}%</span>
          </li>
        );
      })}
    </ul>
  );
}

/** Ranked list with share bars (Board UI bar list). */
export function BarList({ rows, max }: { rows: { key: string; label: ReactNode; value: number; hint?: ReactNode }[]; max?: number }) {
  const m = max ?? Math.max(...rows.map((r) => r.value));
  return (
    <ul className="flex flex-col gap-2.5">
      {rows.map((r, i) => (
        <li key={r.key} className="relative flex h-9 items-center justify-between gap-3">
          <span className="grow-row absolute inset-y-0 start-0 rounded-[6px] bg-subtle transition-[width] duration-700 ease-out" style={{ width: `calc((100% - 72px) * ${r.value / m})`, "--i": i } as CSSProperties} aria-hidden />
          <span className="relative z-[1] flex min-w-0 items-center gap-2 px-2.5 text-body">{r.label}</span>
          <span className="relative z-[1] flex items-center gap-2 text-body-strong tabular-nums">{r.value}{r.hint}</span>
        </li>
      ))}
    </ul>
  );
}

/** Tiny trend line for KPI cards; the last point is green. */
export function Sparkline({ values, width = 120, height = 40, label }: { values: number[]; width?: number; height?: number; label: string }) {
  const mn = Math.min(...values), mx = Math.max(...values);
  const pts = values.map((v, i) => [3 + (i * (width - 6)) / (values.length - 1), height - 4 - ((v - mn) / (mx - mn || 1)) * (height - 10)]);
  const last = pts[pts.length - 1];
  return (
    <svg width={width} height={height} role="img" aria-label={label} className="shrink-0 overflow-visible">
      <polyline points={pts.map((p) => p.join(",")).join(" ")} pathLength={1} fill="none" stroke="var(--foreground)" strokeWidth={1.5} strokeLinejoin="round" strokeLinecap="round" className="animate-draw [stroke-dasharray:1]" />
      <circle cx={last[0]} cy={last[1]} r={4} fill="var(--primary)" stroke="var(--card)" strokeWidth={2} className="animate-fade-in [animation-delay:900ms]" />
    </svg>
  );
}
