import { queryOptions, useQuery } from "@tanstack/react-query";
import { fullName } from "@/shared/lib/patient";
import { assistantKeys } from "./keys";
import { toThread, toThreads } from "./mappers";
import { assistantService } from "./service";

export const assistantThreadsOptions = () =>
  queryOptions({ queryKey: assistantKeys.lists(), queryFn: assistantService.threads, select: toThreads });

export const assistantThreadOptions = (id: string) =>
  queryOptions({ queryKey: assistantKeys.detail(id), queryFn: () => assistantService.thread(id), select: toThread });

// The patient a conversation is about: only the name is shown.
export const useAssistantPatient = (id?: string) =>
  useQuery({ queryKey: assistantKeys.patient(id ?? ""), queryFn: () => assistantService.patient(id!), enabled: !!id, select: fullName });

export const useAssistantThreads = () => useQuery(assistantThreadsOptions());

export const useAssistantThread = (id?: string) => useQuery({ ...assistantThreadOptions(id ?? ""), enabled: !!id });
