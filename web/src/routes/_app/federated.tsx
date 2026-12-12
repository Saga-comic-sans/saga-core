import { createFileRoute } from "@tanstack/react-router";
import { FederatedPage, federatedListOptions, federatedOverviewOptions } from "@/features/federated";
import { RouteError } from "@/shared/components/common/route-error";

export const Route = createFileRoute("/_app/federated")({
  loader: ({ context }) =>
    Promise.all([context.queryClient.ensureQueryData(federatedListOptions()), context.queryClient.ensureQueryData(federatedOverviewOptions())]),
  errorComponent: RouteError,
  component: FederatedPage,
});
