import type { Analytics } from "../types";

export interface AnalyticsView extends Analytics {
  flowTotal: number;
  stayPeak: number;
  fullWard?: { ward: string; pct: number };
}

export function toAnalyticsView(a: Analytics): AnalyticsView {
  const peak = a.stay.reduce((best, b, i) => (b.count > a.stay[best].count ? i : best), 0);
  const full = a.wards.filter((w) => w.total > 0 && w.used / w.total >= 0.9).sort((x, y) => y.used / y.total - x.used / x.total)[0];
  return {
    ...a,
    flowTotal: a.flow.reduce((s, f) => s + f.count, 0),
    stayPeak: peak,
    fullWard: full && { ward: full.ward, pct: Math.round((full.used / full.total) * 100) },
  };
}
