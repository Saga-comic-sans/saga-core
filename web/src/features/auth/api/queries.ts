import { queryOptions, useQuery } from "@tanstack/react-query";
import { isApiError } from "@/shared/api/errors";
import { authKeys } from "./keys";
import { authService } from "./service";

export const meQueryOptions = () =>
  queryOptions({
    queryKey: authKeys.me,
    queryFn: authService.me,
    staleTime: 5 * 60_000,
  });

export const useMe = () => useQuery(meQueryOptions());

export const departmentsQueryOptions = () =>
  queryOptions({ queryKey: authKeys.departments, queryFn: authService.departments, staleTime: 60_000, refetchInterval: 60_000 });

export const useDepartments = () => useQuery(departmentsQueryOptions());

/** This node's id and hospital name, public: shown on the sign-in page. */
export const useNodeIdentity = () =>
  useQuery({ queryKey: ["health"], queryFn: authService.identity, staleTime: Infinity, select: (h) => ({ node: h.node, hospital: h.hospital }) });

export const useDemoSecondFactorCode = (enabled: boolean) =>
  useQuery({
    queryKey: authKeys.demoSecondFactor,
    queryFn: () => authService.demoSecondFactorCode().then((r) => r.code, (e: unknown) => (isApiError(e, 404) ? null : Promise.reject(e))),
    enabled,
    staleTime: 0,
    refetchInterval: enabled ? 15_000 : false,
  });
