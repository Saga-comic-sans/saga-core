import { client } from "@/shared/api/client";
import type { AnalyticsPeriod } from "../types";

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
export const analyticsService = {
  get: async (dept: string, period: AnalyticsPeriod) =>
    (await client.GET("/departments/{dept}/analytics", { params: { path: { dept }, query: { period } } })).data!,
  /** The CSV report of the same data, one section per widget. */
  exportCsv: async (dept: string, period: AnalyticsPeriod) =>
    (await client.GET("/departments/{dept}/analytics.csv", { params: { path: { dept }, query: { period } }, parseAs: "blob" })).data!,
};
