export const federatedKeys = {
  all: ["federated"] as const,
  overview: () => [...federatedKeys.all, "overview"] as const,
  lists: () => [...federatedKeys.all, "list"] as const,
  detail: (id: string) => [...federatedKeys.all, "detail", id] as const,
};
