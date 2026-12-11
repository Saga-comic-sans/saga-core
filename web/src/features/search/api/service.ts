import { client } from "@/shared/api/client";

export const searchService = {
  search: async (q: string, dept: string, signal?: AbortSignal) => (await client.GET("/search", { params: { query: { q, dept } }, signal })).data!,
  requestAccess: async (body: { hospitalId: string; patientRef: string; reason: string }) => (await client.POST("/access-requests", { body })).data!,
};
