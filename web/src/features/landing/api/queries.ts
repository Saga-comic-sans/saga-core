import { queryOptions, useQuery } from "@tanstack/react-query";
import { landingKeys } from "./keys";
import { toLanding } from "./mappers";
import { landingService } from "./service";

export const landingListOptions = () =>
  queryOptions({
    queryKey: landingKeys.lists(),
    queryFn: () => landingService.list(),
    select: (rows) => rows.map(toLanding),
  });

export const useLandingList = () => useQuery(landingListOptions());
