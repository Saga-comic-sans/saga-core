import { queryOptions, useQuery } from "@tanstack/react-query";
import { isApiError } from "@/shared/api/errors";
import { authKeys } from "./keys";
import { authService } from "./service";

/** The session probe: a 401 means "signed out" (4xx are never retried, see main.tsx). */
export const meQueryOptions = () =>
  queryOptions({
    queryKey: authKeys.me,
    queryFn: authService.me,
    staleTime: 5 * 60_000,
  });

export const useMe = () => useQuery(meQueryOptions());

export const departmentsQueryOptions = () =>
  queryOptions({ queryKey: authKeys.departments, queryFn: authService.departments, staleTime: Infinity });

export const useDepartments = () => useQuery(departmentsQueryOptions());

/** The demo code hint; `null` when the node is not a demo node (404). */
export const useDemoSecondFactorCode = (enabled: boolean) =>
  useQuery({
    queryKey: authKeys.demoSecondFactor,
    queryFn: () => authService.demoSecondFactorCode().then((r) => r.code, (e: unknown) => (isApiError(e, 404) ? null : Promise.reject(e))),
    enabled,
    staleTime: 0,
    // TOTP codes roll over every 30 s.
    refetchInterval: enabled ? 15_000 : false,
  });
