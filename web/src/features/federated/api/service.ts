import { client } from "@/shared/api/client";

const path = (id: string) => ({ params: { path: { id } } });

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
export const federatedService = {
  overview: async () => (await client.GET("/federated/overview")).data!,
  sessions: async () => (await client.GET("/federated/sessions")).data!,
  session: async (id: string) => (await client.GET("/federated/sessions/{id}", path(id))).data!,
  cancel: async (id: string) => (await client.POST("/federated/sessions/{id}/cancel", path(id))).data!,
};
