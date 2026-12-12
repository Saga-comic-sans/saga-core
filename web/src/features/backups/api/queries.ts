import { queryOptions, useQuery } from "@tanstack/react-query";
import { backupsKeys } from "./keys";
import { toBackupOverview } from "./mappers";
import { backupsService } from "./service";

export const backupOverviewOptions = () =>
  queryOptions({
    queryKey: backupsKeys.overview(),
    queryFn: () => backupsService.overview(),
    select: toBackupOverview,
    refetchInterval: 10_000,
  });

export const useBackupOverview = () => useQuery(backupOverviewOptions());
