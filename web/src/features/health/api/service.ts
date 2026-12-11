import { client } from "@/shared/api/client";

export const healthService = {
  get: async () => (await client.GET("/healthz")).data!,
};
