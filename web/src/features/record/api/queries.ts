import { queryOptions, useQuery } from "@tanstack/react-query";
import { recordKeys } from "./keys";
import { toPeerHospitals } from "./mappers";
import { recordService } from "./service";

export const patientQueryOptions = (id: string) => queryOptions({ queryKey: recordKeys.detail(id), queryFn: () => recordService.patient(id) });
/** One patient with the live record. An empty id (no patient picked) does not fetch. */
export const usePatient = (id: string) => useQuery({ ...patientQueryOptions(id), enabled: !!id });

export const usePatientFiles = (id: string) => useQuery({ queryKey: recordKeys.files(id), queryFn: () => recordService.files(id) });

/** Heartbeat every 10 s; returns the other members with this record open on this node. */
export const usePresence = (id: string, isEditing: () => boolean) =>
  useQuery({ queryKey: recordKeys.presence(id), queryFn: () => recordService.presence(id, isEditing()), refetchInterval: 10_000, retry: false });

export const useMe = () => useQuery({ queryKey: recordKeys.me, queryFn: recordService.me, staleTime: 5 * 60_000 });
export const useStaff = () => useQuery({ queryKey: recordKeys.staff, queryFn: recordService.staff });
export const usePeerHospitals = () => useQuery({ queryKey: recordKeys.hospitals, queryFn: recordService.hospitals, select: toPeerHospitals });
