import { keepPreviousData, queryOptions, useQuery } from "@tanstack/react-query";
import { patientsKeys } from "./keys";
import { toAttendings, toPatientPage } from "./mappers";
import { patientsService } from "./service";
import type { PatientQuery } from "../types";

export const patientsListOptions = (query: PatientQuery) =>
  queryOptions({ queryKey: patientsKeys.list(query), queryFn: () => patientsService.list(query), select: toPatientPage, placeholderData: keepPreviousData });
export const usePatients = (query: PatientQuery) => useQuery(patientsListOptions(query));

export const columnsQueryOptions = (dept: string) => queryOptions({ queryKey: patientsKeys.columns(dept), queryFn: () => patientsService.columns(dept) });
export const useColumns = (dept: string) => useQuery(columnsQueryOptions(dept));

export const useStaff = () => useQuery({ queryKey: patientsKeys.staff, queryFn: patientsService.staff });
export const useAttendings = () => useQuery({ queryKey: patientsKeys.staff, queryFn: patientsService.staff, select: toAttendings });
export const useMe = () => useQuery({ queryKey: patientsKeys.me, queryFn: patientsService.me, staleTime: 5 * 60_000 });
