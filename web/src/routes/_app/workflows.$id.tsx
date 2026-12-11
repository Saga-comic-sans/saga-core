import { createFileRoute } from "@tanstack/react-router";
import { WorkflowBuilderPage, hospitalsOptions, workflowDetailOptions } from "@/features/workflows";
import { RouteError } from "@/shared/components/common/route-error";

export const Route = createFileRoute("/_app/workflows/$id")({
  loader: ({ context, params }) =>
    Promise.all([context.queryClient.ensureQueryData(workflowDetailOptions(params.id)), context.queryClient.ensureQueryData(hospitalsOptions())]),
  errorComponent: RouteError,
  component: WorkflowBuilderPage,
});
