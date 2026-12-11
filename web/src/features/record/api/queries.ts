import { queryOptions, useQuery } from "@tanstack/react-query";
import { recordKeys } from "./keys";
import { toPeerHospitals } from "./mappers";
import { recordService } from "./service";

export const patientQueryOptions = (id: string) => queryOptions({ queryKey: recordKeys.detail(id), queryFn: () => recordService.patient(id) });
/** One patient with the live record. An empty id (no patient picked) does not fetch. */
export const usePatient = (id: string) => useQuery({ ...patientQueryOptions(id), enabled: !!id });

export const usePatientFiles = (id: string) => useQuery({ queryKey: recordKeys.files(id), queryFn: () => recordService.files(id) });

export const useStaff = () => useQuery({ queryKey: recordKeys.staff, queryFn: recordService.staff });
export const usePeerHospitals = () => useQuery({ queryKey: recordKeys.hospitals, queryFn: recordService.hospitals, select: toPeerHospitals });
