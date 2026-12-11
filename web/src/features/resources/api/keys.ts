export const resourcesKeys = {
  all: ["resources"] as const,
  lists: () => [...resourcesKeys.all, "list"] as const,
  list: (dept: string) => [...resourcesKeys.lists(), dept] as const,
};
