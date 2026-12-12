import { queryOptions, useQuery } from "@tanstack/react-query";
import { federatedKeys } from "./keys";
import { isSessionLive, toOverview, toSession, toSessionDetail } from "./mappers";
import { federatedService } from "./service";

/** There is no live event stream for training: the views poll the node instead. */
const LIST_POLL_MS = 10_000;
const DETAIL_POLL_MS = 5_000;
const OVERVIEW_POLL_MS = 30_000;

export const federatedOverviewOptions = () =>
  queryOptions({
    queryKey: federatedKeys.overview(),
    queryFn: () => federatedService.overview(),
    select: toOverview,
    refetchInterval: OVERVIEW_POLL_MS,
  });
export const useFederatedOverview = () => useQuery(federatedOverviewOptions());

export const federatedListOptions = () =>
  queryOptions({
    queryKey: federatedKeys.lists(),
    queryFn: () => federatedService.sessions(),
    select: (rows) => rows.map(toSession),
    refetchInterval: LIST_POLL_MS,
  });
export const useFederatedSessions = () => useQuery(federatedListOptions());

/** Polls every 5 s while a round runs or the final model is still scoring patients; otherwise once. */
export const federatedSessionOptions = (id: string) =>
  queryOptions({
    queryKey: federatedKeys.detail(id),
    queryFn: () => federatedService.session(id),
    enabled: !!id,
    select: toSessionDetail,
    refetchInterval: (query) => {
      const wire = query.state.data;
      return wire && isSessionLive(toSession(wire.session)) ? DETAIL_POLL_MS : false;
    },
  });
export const useFederatedSession = (id: string) => useQuery(federatedSessionOptions(id));
