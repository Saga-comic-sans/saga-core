import { client } from "@/shared/api/client";
import type { AnalyticsPeriod } from "../types";

export const analyticsService = {
  get: async (dept: string, period: AnalyticsPeriod) =>
    (await client.GET("/departments/{dept}/analytics", { params: { path: { dept }, query: { period } } })).data!,
  exportCsv: async (dept: string, period: AnalyticsPeriod) =>
    (await client.GET("/departments/{dept}/analytics.csv", { params: { path: { dept }, query: { period } }, parseAs: "blob" })).data!,
};
