import { queryOptions, useQuery } from "@tanstack/react-query";
import { notificationsKeys } from "./keys";
import { toInbox } from "./mappers";
import { notificationsService } from "./service";

// No polling: GET /events "notification" invalidates notificationsKeys.all.
export const notificationsListOptions = () =>
  queryOptions({ queryKey: notificationsKeys.lists(), queryFn: notificationsService.list, select: toInbox });

export const useNotifications = () => useQuery(notificationsListOptions());
