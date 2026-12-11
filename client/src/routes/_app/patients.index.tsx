import { createFileRoute } from "@tanstack/react-router";
import { PageHeader } from "@/components/shell/page-header";

export const Route = createFileRoute("/_app/patients/")({
  validateSearch: (s: Record<string, unknown>): { new?: number } => (s.new ? { new: 1 } : {}),
  component: () => <PageHeader title="Patients" />,
});
