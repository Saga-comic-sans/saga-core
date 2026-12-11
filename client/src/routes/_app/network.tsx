import { createFileRoute } from "@tanstack/react-router";

export const Route = createFileRoute("/_app/network")({
  component: () => <h1 className="text-page-title">Network</h1>,
});
