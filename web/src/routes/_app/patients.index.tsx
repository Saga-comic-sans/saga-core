import { createFileRoute } from "@tanstack/react-router";
import { columnsQueryOptions, parsePatientsSearch, PatientsPage, patientsListOptions, toPatientQuery } from "@/features/patients";
import { useDepartment } from "@/stores/ui";
import { RouteError } from "@/shared/components/common/route-error";

export const Route = createFileRoute("/_app/patients/")({
  validateSearch: parsePatientsSearch,
  loader: ({ context, location }) => {
    const { dept } = useDepartment.getState();
    return Promise.all([
      context.queryClient.ensureQueryData(patientsListOptions(toPatientQuery(dept, parsePatientsSearch(location.search)))),
      context.queryClient.ensureQueryData(columnsQueryOptions(dept)),
    ]);
  },
  errorComponent: RouteError,
  component: PatientsPage,
});
