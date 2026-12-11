import { createFileRoute } from "@tanstack/react-router";

export const Route = createFileRoute("/_app/settings")({
  component: () => <h1 className="text-page-title">Settings</h1>,
});
