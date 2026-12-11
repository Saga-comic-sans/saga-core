import type { components } from "@/shared/api/schema.gen";

export type SearchHit = components["schemas"]["SearchHit"];
export type AccessRequest = components["schemas"]["AccessRequest"];

export const MIN_QUERY = 2;
