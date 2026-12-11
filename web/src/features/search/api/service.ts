import { client } from "@/shared/api/client";

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
export const searchService = {
  search: async (q: string, dept: string, signal?: AbortSignal) => (await client.GET("/search", { params: { query: { q, dept } }, signal })).data!,
  requestAccess: async (body: { hospitalId: string; patientRef: string; reason: string }) => (await client.POST("/access-requests", { body })).data!,
};
