import { keepPreviousData, queryOptions, useQuery } from "@tanstack/react-query";
import { settingsKeys } from "./keys";
import { AUDIT_PAGE_SIZE, toAuditPage, toRoleNames } from "./mappers";
import { settingsService } from "./service";

export const settingsQueryOptions = () => queryOptions({ queryKey: settingsKeys.node(), queryFn: settingsService.get });
export const useSettings = () => useQuery(settingsQueryOptions());

export const useMe = () => useQuery({ queryKey: settingsKeys.me, queryFn: settingsService.me, staleTime: 5 * 60_000 });
export const useSessions = () => useQuery({ queryKey: settingsKeys.sessions(), queryFn: settingsService.sessions });

export const useDepartments = () => useQuery({ queryKey: settingsKeys.departments, queryFn: settingsService.departments, staleTime: Infinity });
export const useRoleNames = () => useQuery({ queryKey: settingsKeys.roles(), queryFn: settingsService.roles, staleTime: Infinity, select: toRoleNames });
export const useStaff = () => useQuery({ queryKey: settingsKeys.staff(), queryFn: settingsService.staff });

export const useHospitals = () => useQuery({ queryKey: settingsKeys.hospitals(), queryFn: settingsService.hospitals, refetchInterval: 30_000 });

export const useAuditPage = (page: number) =>
  useQuery({
    queryKey: settingsKeys.auditPage(page),
    queryFn: () => settingsService.audit(page, AUDIT_PAGE_SIZE),
    select: toAuditPage,
    placeholderData: keepPreviousData,
  });
export const useAuditVerify = () => useQuery({ queryKey: settingsKeys.auditVerify(), queryFn: settingsService.verifyAudit });
