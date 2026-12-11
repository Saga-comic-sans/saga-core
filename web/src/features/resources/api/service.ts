import { client } from "@/shared/api/client";
import type { NewResource, ResourcePatch } from "../types";

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
// The client's error middleware throws ApiError on non-2xx, so `data` is set on return.
export const resourcesService = {
  list: async (dept: string) => (await client.GET("/departments/{dept}/resources", { params: { path: { dept } } })).data!,
  create: async (body: NewResource) => (await client.POST("/resources", { body })).data!,
  update: async (id: string, body: ResourcePatch, version?: number) =>
    (await client.PATCH("/resources/{id}", { params: { path: { id }, header: version === undefined ? undefined : { "If-Match": version } }, body })).data!,
  setShared: async (id: string, shared: boolean) => (await client.PUT("/resources/{id}/shared", { params: { path: { id } }, body: { shared } })).data!,
};
