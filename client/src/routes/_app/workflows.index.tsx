import { createFileRoute } from "@tanstack/react-router";

export const Route = createFileRoute("/_app/workflows/")({
  validateSearch: (s: Record<string, unknown>): { run?: string; tab?: string } => ({ ...(typeof s.run === "string" ? { run: s.run } : {}), ...(typeof s.tab === "string" ? { tab: s.tab } : {}) }),
  component: () => <h1 className="text-page-title">Workflows</h1>,
});
