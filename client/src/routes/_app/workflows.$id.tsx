import { createFileRoute } from "@tanstack/react-router";

export const Route = createFileRoute("/_app/workflows/$id")({
  component: () => <h1 className="text-page-title">Workflow builder</h1>,
});
