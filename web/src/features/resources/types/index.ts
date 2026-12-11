import type { components } from "@/shared/api/schema.gen";

type S = components["schemas"];
export type Resource = S["Resource"];
export type ResourceType = S["ResourceType"];
export type ResourceStatus = S["ResourceStatus"];
export type ResourceSummary = S["ResourceSummary"];
export type ResourceKpis = ResourceSummary["kpis"];
export type NewResource = S["NewResource"];
export type ResourcePatch = S["ResourcePatch"];

/** Resource list tabs; "all" shows every type. */
export const RESOURCE_TABS = ["all", "bed", "equipment", "blood", "pharmacy"] as const;
export type ResourceTab = (typeof RESOURCE_TABS)[number];

/** View state kept in the URL (`/resources?tab=blood&q=O−&status=low`). */
export interface ResourcesSearch {
  tab?: ResourceTab;
  q?: string;
  status?: ResourceStatus;
}
