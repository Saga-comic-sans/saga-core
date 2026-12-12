import { queryOptions, useQuery } from "@tanstack/react-query";
import { healthKeys } from "./keys";
import { toHealth } from "./mappers";
import { healthService } from "./service";

export const healthOptions = () =>
  queryOptions({
    queryKey: healthKeys.all,
    queryFn: () => healthService.get(),
    select: toHealth,
  });

export const useHealth = () => useQuery(healthOptions());

/** This node's id and hospital name ("this node" until known). */
export const useNodeIdentity = () => {
  const { data } = useQuery({ ...healthOptions(), staleTime: Infinity });
  return { node: data?.node ?? "this node", hospital: data?.hospital ?? "" };
};
