import type { Resource, ResourceSummary, ResourceTab } from "../types";

export const isStock = (r: Pick<Resource, "type">) => r.type === "blood" || r.type === "pharmacy";

export const countByTab = (s: ResourceSummary): Record<ResourceTab, number> => {
  const out: Record<ResourceTab, number> = { all: s.items.length, bed: 0, equipment: 0, blood: 0, pharmacy: 0 };
  for (const r of s.items) out[r.type] += 1;
  return out;
};
