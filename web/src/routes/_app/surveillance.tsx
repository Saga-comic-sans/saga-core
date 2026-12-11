import { createFileRoute } from "@tanstack/react-router";
import { alertsQueryOptions, parseSurveillanceSearch, signalsQueryOptions, SurveillancePage } from "@/features/surveillance";
import { RouteError } from "@/shared/components/common/route-error";

export const Route = createFileRoute("/_app/surveillance")({
  // state=all shows resolved and dismissed alerts too; a bad URL falls back to the live list.
  validateSearch: parseSurveillanceSearch,
  loader: ({ context }) =>
    Promise.all([context.queryClient.ensureQueryData(alertsQueryOptions("live")), context.queryClient.ensureQueryData(signalsQueryOptions())]),
  errorComponent: RouteError,
  component: SurveillancePage,
});
