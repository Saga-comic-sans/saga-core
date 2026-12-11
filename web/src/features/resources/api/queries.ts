import { queryOptions, useQuery } from "@tanstack/react-query";
import { resourcesKeys } from "./keys";
import { resourcesService } from "./service";

export const resourcesListOptions = (dept: string) =>
  queryOptions({ queryKey: resourcesKeys.list(dept), queryFn: () => resourcesService.list(dept) });

export const useResources = (dept: string) => useQuery(resourcesListOptions(dept));
