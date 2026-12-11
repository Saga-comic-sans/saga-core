import type { components } from "@/shared/api/schema.gen";

export type Analytics = components["schemas"]["Analytics"];

export const ANALYTICS_PERIODS = ["week", "month", "year"] as const;
export type AnalyticsPeriod = (typeof ANALYTICS_PERIODS)[number];

export interface AnalyticsSearch {
  period?: AnalyticsPeriod;
}
