import type { Resource, ResourceSummary, ResourceTab } from "../types";

// Schema type -> UI type. The wire shape is already what the page shows; these derive view values.

/** Whether the resource is counted (blood bank, pharmacy) rather than one bed or device. */
export const isStock = (r: Pick<Resource, "type">) => r.type === "blood" || r.type === "pharmacy";

/** Items per tab, for the tab counters. */
export const countByTab = (s: ResourceSummary): Record<ResourceTab, number> => {
  const out: Record<ResourceTab, number> = { all: s.items.length, bed: 0, equipment: 0, blood: 0, pharmacy: 0 };
  for (const r of s.items) out[r.type] += 1;
  return out;
};
