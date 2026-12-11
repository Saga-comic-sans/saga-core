import { createFileRoute } from "@tanstack/react-router";

export const Route = createFileRoute("/_app/patients/")({
  component: () => <h1 className="text-page-title">Patients</h1>,
});
