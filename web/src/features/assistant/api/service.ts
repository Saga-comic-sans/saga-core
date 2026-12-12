import { client } from "@/shared/api/client";
import type { AskInput } from "../types";

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
// The client's error middleware throws ApiError on non-2xx, so `data` is set on return.
export const assistantService = {
  threads: async () => (await client.GET("/assistant/threads")).data!,
  thread: async (id: string) => (await client.GET("/assistant/threads/{id}", { params: { path: { id } } })).data!,
  patient: async (id: string) => (await client.GET("/patients/{id}", { params: { path: { id } } })).data!,
  ask: async (body: AskInput) => (await client.POST("/assistant/ask", { body })).data!,
  rename: async (id: string, title: string) =>
    (await client.PATCH("/assistant/threads/{id}", { params: { path: { id } }, body: { title } })).data!,
  remove: async (id: string) => {
    await client.DELETE("/assistant/threads/{id}", { params: { path: { id } } });
  },
};
