import { createFileRoute } from "@tanstack/react-router";

export const Route = createFileRoute("/_app/analytics")({
  component: () => <h1 className="text-page-title">Analytics</h1>,
});
