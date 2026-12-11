import { createFileRoute } from "@tanstack/react-router";

export const Route = createFileRoute("/_app/workflows/")({
  component: () => <h1 className="text-page-title">Workflows</h1>,
});
