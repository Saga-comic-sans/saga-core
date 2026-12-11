import { createFileRoute } from "@tanstack/react-router";

export const Route = createFileRoute("/_app/workflows/")({
  validateSearch: (s: Record<string, unknown>): { run?: string; tab?: string; to?: string } => ({
    ...(typeof s.run === "string" ? { run: s.run } : {}),
    ...(typeof s.tab === "string" ? { tab: s.tab } : {}),
    ...(typeof s.to === "string" ? { to: s.to } : {}),
  }),
  component: () => <h1 className="text-page-title">Workflows</h1>,
});
