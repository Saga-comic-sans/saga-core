import { queryOptions, useQuery } from "@tanstack/react-query";
import { resourcesKeys } from "./keys";
import { resourcesService } from "./service";

export const resourcesListOptions = (dept: string) =>
  queryOptions({ queryKey: resourcesKeys.list(dept), queryFn: () => resourcesService.list(dept) });

export const useResources = (dept: string) => useQuery(resourcesListOptions(dept));

/** Hospitals a resource can be lent to. */
export const useLendTargets = () =>
  useQuery({ queryKey: resourcesKeys.hospitals, queryFn: () => resourcesService.hospitals(), select: (hs) => hs.filter((h) => h.status !== "local") });
