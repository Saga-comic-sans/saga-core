import type { components } from "@/shared/api/schema.gen";

export type Analytics = components["schemas"]["Analytics"];

export const ANALYTICS_PERIODS = ["week", "month", "year"] as const;
export type AnalyticsPeriod = (typeof ANALYTICS_PERIODS)[number];

/** The page's URL state: `?period=year`; month (the default) is left out. */
export interface AnalyticsSearch {
  period?: AnalyticsPeriod;
}
