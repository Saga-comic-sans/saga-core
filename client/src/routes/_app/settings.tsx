import { createFileRoute } from "@tanstack/react-router";
import { PageHeader } from "@/components/shell/page-header";

export const Route = createFileRoute("/_app/settings")({
  validateSearch: (s: Record<string, unknown>): { tab?: string } => (typeof s.tab === "string" ? { tab: s.tab } : {}),
  component: () => <PageHeader title="Settings" />,
});
