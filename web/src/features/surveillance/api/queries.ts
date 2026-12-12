import { queryOptions, useQuery } from "@tanstack/react-query";
import { surveillanceKeys } from "./keys";
import { toAlert, toSignal } from "./mappers";
import { surveillanceService } from "./service";
import type { AlertState } from "../types";

/** There is no live event stream for surveillance: the views poll the node instead. */
const POLL_MS = 60_000;

export const alertsQueryOptions = (state: AlertState) =>
  queryOptions({
    queryKey: surveillanceKeys.alerts(state),
    queryFn: () => surveillanceService.alerts(state),
    select: (rows) => rows.map(toAlert),
    refetchInterval: POLL_MS,
  });
export const useAlerts = (state: AlertState) => useQuery(alertsQueryOptions(state));

export const signalsQueryOptions = () =>
  queryOptions({
    queryKey: surveillanceKeys.signals(),
    queryFn: () => surveillanceService.signals(),
    select: (rows) => rows.map(toSignal),
    refetchInterval: POLL_MS,
  });
export const useSignals = () => useQuery(signalsQueryOptions());

/** Number of live alerts, for the nav badge. */
export const useLiveAlertCount = (enabled = true) => useQuery({ ...alertsQueryOptions("live"), select: (rows) => rows.length, enabled });

/** Node ids of the hospitals with a live alert, for the network map. */
export const useOutbreakNodes = (enabled = true) =>
  useQuery({ ...alertsQueryOptions("live"), select: (rows): ReadonlySet<string> => new Set(rows.map((r) => r.hospital.node)), enabled });
