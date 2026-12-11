import type { AnalyticsPeriod } from "../types";

export const analyticsKeys = {
  all: ["analytics"] as const,
  report: (dept: string, period: AnalyticsPeriod) => [...analyticsKeys.all, "report", dept, period] as const,
};
