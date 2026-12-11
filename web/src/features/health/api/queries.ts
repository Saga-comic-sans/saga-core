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
