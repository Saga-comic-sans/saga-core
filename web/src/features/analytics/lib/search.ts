import { ANALYTICS_PERIODS, type AnalyticsPeriod, type AnalyticsSearch } from "../types";

/** Parse the page's search params; an unknown period falls back to the default instead of erroring. */
export function parseAnalyticsSearch(s: Record<string, unknown>): AnalyticsSearch {
  const period = ANALYTICS_PERIODS.find((p) => p === s.period);
  return period && period !== "month" ? { period } : {};
}

export const periodOf = (s: AnalyticsSearch): AnalyticsPeriod => s.period ?? "month";
