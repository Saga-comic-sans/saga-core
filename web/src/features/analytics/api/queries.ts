import { queryOptions, useQuery } from "@tanstack/react-query";
import { analyticsKeys } from "./keys";
import { toAnalyticsView } from "./mappers";
import { analyticsService } from "./service";
import type { AnalyticsPeriod } from "../types";

export const analyticsQueryOptions = (dept: string, period: AnalyticsPeriod) =>
  queryOptions({
    queryKey: analyticsKeys.report(dept, period),
    queryFn: () => analyticsService.get(dept, period),
    select: toAnalyticsView,
    staleTime: 30_000,
  });

export const useAnalytics = (dept: string, period: AnalyticsPeriod) => useQuery(analyticsQueryOptions(dept, period));
