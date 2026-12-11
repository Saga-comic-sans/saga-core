export const searchKeys = {
  all: ["search"] as const,
  results: (q: string, dept: string) => [...searchKeys.all, "results", dept, q] as const,
};
