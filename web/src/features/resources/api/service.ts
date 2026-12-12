import { client } from "@/shared/api/client";
import type { NewResource, ResourcePatch } from "../types";

export const resourcesService = {
  list: async (dept: string) => (await client.GET("/departments/{dept}/resources", { params: { path: { dept } } })).data!,
  create: async (body: NewResource) => (await client.POST("/resources", { body })).data!,
  update: async (id: string, body: ResourcePatch, version?: number) =>
    (await client.PATCH("/resources/{id}", { params: { path: { id }, header: version === undefined ? undefined : { "If-Match": version } }, body })).data!,
  lend: async (id: string, body: { hospitalId: string; quantity: number; dueAt: string }) =>
    (await client.POST("/resources/{id}/loans", { params: { path: { id } }, body })).data!,
  returnLoan: async (id: string) => (await client.POST("/loans/{id}/return", { params: { path: { id } } })).data!,
  hospitals: async () => (await client.GET("/hospitals")).data!,
  setShared: async (id: string, shared: boolean) => (await client.PUT("/resources/{id}/shared", { params: { path: { id } }, body: { shared } })).data!,
};
