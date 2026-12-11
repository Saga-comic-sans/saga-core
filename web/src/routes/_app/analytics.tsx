import { createFileRoute } from "@tanstack/react-router";
import { AnalyticsPage, analyticsQueryOptions, parseAnalyticsSearch, periodOf } from "@/features/analytics";
import { RouteError } from "@/shared/components/common/route-error";
import { useDepartment } from "@/stores/ui";

export const Route = createFileRoute("/_app/analytics")({
  validateSearch: parseAnalyticsSearch,
  loader: ({ context, location }) => {
    const { dept } = useDepartment.getState();
    void context.queryClient.prefetchQuery(analyticsQueryOptions(dept, periodOf(parseAnalyticsSearch(location.search))));
  },
  errorComponent: RouteError,
  component: AnalyticsPage,
});
