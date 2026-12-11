import { queryOptions, useQuery } from "@tanstack/react-query";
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
