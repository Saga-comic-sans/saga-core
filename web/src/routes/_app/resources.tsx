import { createFileRoute } from "@tanstack/react-router";
import { RESOURCE_TABS, ResourcesPage, resourcesListOptions, type ResourceStatus, type ResourceTab, type ResourcesSearch } from "@/features/resources";
import { useDepartment } from "@/stores/ui";

const STATUSES: ResourceStatus[] = ["available", "in-use", "maintenance", "reserved", "low", "ready", "on-loan"];

export const Route = createFileRoute("/_app/resources")({
  // A bad URL falls back to the defaults instead of erroring.
  validateSearch: (s: Record<string, unknown>): ResourcesSearch => {
    const tab = RESOURCE_TABS.includes(s.tab as ResourceTab) && s.tab !== "all" ? (s.tab as ResourceTab) : undefined;
    const status = STATUSES.includes(s.status as ResourceStatus) ? (s.status as ResourceStatus) : undefined;
    const q = typeof s.q === "string" && s.q.trim() ? s.q : undefined;
    return { ...(tab && { tab }), ...(q && { q }), ...(status && { status }) };
  },
  loader: ({ context }) => context.queryClient.ensureQueryData(resourcesListOptions(useDepartment.getState().dept)),
  component: ResourcesPage,
});
