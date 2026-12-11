import type { components } from "@/shared/api/schema.gen";

export type SearchHit = components["schemas"]["SearchHit"];
export type AccessRequest = components["schemas"]["AccessRequest"];

/** Shortest query the node searches for; shorter ones return nothing without a request. */
export const MIN_QUERY = 2;
