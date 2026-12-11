import { createFileRoute } from "@tanstack/react-router";

export const Route = createFileRoute("/_app/patients/$id")({
  component: () => <h1 className="text-page-title">Patient record</h1>,
});
