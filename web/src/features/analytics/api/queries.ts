import { queryOptions, useQuery } from "@tanstack/react-query";
import { analyticsKeys } from "./keys";
import { toAnalyticsView } from "./mappers";
import { analyticsService } from "./service";
import type { AnalyticsPeriod } from "../types";

// No placeholderData: a period or department change shows skeletons, not the old numbers under a new label.
export const analyticsQueryOptions = (dept: string, period: AnalyticsPeriod) =>
  queryOptions({
    queryKey: analyticsKeys.report(dept, period),
    queryFn: () => analyticsService.get(dept, period),
    select: toAnalyticsView,
    staleTime: 30_000,
  });

export const useAnalytics = (dept: string, period: AnalyticsPeriod) => useQuery(analyticsQueryOptions(dept, period));
