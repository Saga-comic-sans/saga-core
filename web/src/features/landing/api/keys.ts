export const landingKeys = {
  all: ["landing"] as const,
  lists: () => [...landingKeys.all, "list"] as const,
  detail: (id: string) => [...landingKeys.all, "detail", id] as const,
};
