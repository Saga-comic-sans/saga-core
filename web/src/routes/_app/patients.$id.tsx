import { createFileRoute } from "@tanstack/react-router";
import { patientQueryOptions, RecordPage, type RecordSearch } from "@/features/record";
import { RouteError } from "@/shared/components/common/route-error";

export const Route = createFileRoute("/_app/patients/$id")({
  validateSearch: (s: Record<string, unknown>): RecordSearch => (s.share ? { share: 1 } : {}),
  loader: ({ context, params }) => context.queryClient.ensureQueryData(patientQueryOptions(params.id)),
  errorComponent: RouteError,
  component: RecordPage,
});
