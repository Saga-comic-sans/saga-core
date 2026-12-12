import { queryOptions, useQuery } from "@tanstack/react-query";
import { workflowsKeys } from "./keys";
import { toWorkflow } from "./mappers";
import { workflowsService } from "./service";

export const workflowsListOptions = () =>
  queryOptions({
    queryKey: workflowsKeys.lists(),
    queryFn: () => workflowsService.list(),
    select: (rows) => rows.map(toWorkflow),
  });

export const workflowOptions = (id: string) =>
  queryOptions({ queryKey: workflowsKeys.detail(id), queryFn: () => workflowsService.get(id), select: toWorkflow });

export const requestsOptions = () =>
  queryOptions({ queryKey: workflowsKeys.requests, queryFn: () => workflowsService.requests(), refetchInterval: 15_000 });

export const useWorkflows = () => useQuery(workflowsListOptions());
export const useWorkflow = (id: string) => useQuery(workflowOptions(id));
export const useRequests = () => useQuery(requestsOptions());
/** A run's log; refreshed by the live "request" events (key under "requests") and every 5 s while open. */
export const useRequestLog = (id: string) =>
  useQuery({ queryKey: workflowsKeys.log(id), queryFn: () => workflowsService.log(id), refetchInterval: 5_000 });

export const useNetworkHospital = (id: string) =>
  useQuery({ queryKey: [...workflowsKeys.hospitals, id], queryFn: () => workflowsService.hospital(id), refetchInterval: 15_000 });

export const useNetworkHospitals = () =>
  useQuery({ queryKey: workflowsKeys.hospitals, queryFn: () => workflowsService.hospitals(), refetchInterval: 30_000 });
