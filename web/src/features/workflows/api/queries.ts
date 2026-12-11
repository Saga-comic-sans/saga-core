import { queryOptions, useQuery } from "@tanstack/react-query";
import { workflowsKeys } from "./keys";
import { toRequests, toWorkflow, toWorkflows } from "./mappers";
import { workflowsService } from "./service";

export const workflowsListOptions = () =>
  queryOptions({ queryKey: workflowsKeys.lists(), queryFn: workflowsService.list, select: toWorkflows });

export const workflowDetailOptions = (id: string) =>
  queryOptions({ queryKey: workflowsKeys.detail(id), queryFn: () => workflowsService.get(id), select: toWorkflow });

export const requestsListOptions = () =>
  queryOptions({ queryKey: workflowsKeys.requests(), queryFn: workflowsService.requests, select: toRequests, refetchInterval: 30_000 });

export const hospitalsOptions = () =>
  queryOptions({ queryKey: workflowsKeys.hospitals(), queryFn: workflowsService.hospitals, refetchInterval: 30_000 });

export const useWorkflows = () => useQuery(workflowsListOptions());
export const useWorkflow = (id: string) => useQuery(workflowDetailOptions(id));
export const useRequests = () => useQuery(requestsListOptions());
export const useHospitals = () => useQuery(hospitalsOptions());

/** Pending incoming requests: the nav badge and the inbox. */
export const usePendingIncoming = () =>
  useQuery({ ...requestsListOptions(), select: (rows) => rows.filter((r) => r.direction === "incoming" && r.status === "pending").length });
