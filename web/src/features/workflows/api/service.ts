import { client } from "@/shared/api/client";
import type { WorkflowWire } from "../types";

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
export const workflowsService = {
  list: async () => (await client.GET("/workflows")).data!,
  get: async (id: string) => (await client.GET("/workflows/{id}", { params: { path: { id } } })).data!,
  create: async () => (await client.POST("/workflows")).data!,
  save: async (body: WorkflowWire) =>
    (await client.PUT("/workflows/{id}", { params: { path: { id: body.id }, header: { "If-Match": body.version } }, body })).data!,
  publish: async (id: string) => (await client.POST("/workflows/{id}/publish", { params: { path: { id } } })).data!,
  setStatus: async (id: string, status: "active" | "archived") =>
    (await client.PATCH("/workflows/{id}/status", { params: { path: { id } }, body: { status } })).data!,
  run: async (id: string, values: Record<string, string>, targets?: string[]) =>
    (await client.POST("/workflows/{id}/runs", { params: { path: { id } }, body: { values, ...(targets?.length ? { targets } : {}) } })).data!,

  requests: async () => (await client.GET("/requests")).data!,
  respond: async (id: string, status: "accepted" | "declined", note?: string) =>
    (await client.POST("/requests/{id}/respond", { params: { path: { id } }, body: { status, ...(note ? { note } : {}) } })).data!,
  fulfil: async (id: string) => (await client.POST("/requests/{id}/fulfil", { params: { path: { id } } })).data!,

  hospitals: async () => (await client.GET("/hospitals")).data!,
};
