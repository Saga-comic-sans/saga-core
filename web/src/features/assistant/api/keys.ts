export const assistantKeys = {
  all: ["assistant"] as const,
  lists: () => [...assistantKeys.all, "list"] as const,
  detail: (id: string) => [...assistantKeys.all, "detail", id] as const,
  patient: (id: string) => [...assistantKeys.all, "patient", id] as const,
};
