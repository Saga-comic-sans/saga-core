import { client } from "@/shared/api/client";

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
// The client's error middleware throws ApiError on non-2xx, so `data` is set on return.
export const healthService = {
  get: async () => (await client.GET("/healthz")).data!,
};
