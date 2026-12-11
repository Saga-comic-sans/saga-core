import { createFileRoute } from "@tanstack/react-router";
import { WORKFLOWS_TABS, WorkflowsPage, hospitalsOptions, requestsListOptions, workflowsListOptions, type WorkflowsSearch, type WorkflowsTab } from "@/features/workflows";
import { RouteError } from "@/shared/components/common/route-error";

export const Route = createFileRoute("/_app/workflows/")({
  validateSearch: (s: Record<string, unknown>): WorkflowsSearch => {
    const tab = WORKFLOWS_TABS.includes(s.tab as WorkflowsTab) && s.tab !== "workflows" ? (s.tab as WorkflowsTab) : undefined;
    const run = typeof s.run === "string" && s.run ? s.run : undefined;
    const to = typeof s.to === "string" && s.to ? s.to : undefined;
    return { ...(tab && { tab }), ...(run && { run }), ...(to && { to }) };
  },
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData(workflowsListOptions()),
      context.queryClient.ensureQueryData(requestsListOptions()),
      context.queryClient.ensureQueryData(hospitalsOptions()),
    ]),
  errorComponent: RouteError,
  component: WorkflowsPage,
});
