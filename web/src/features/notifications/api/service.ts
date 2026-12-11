import { client } from "@/shared/api/client";

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
export const notificationsService = {
  list: async () => (await client.GET("/notifications")).data!,
  /** No ids marks every visible notification read. */
  markRead: async (ids?: string[]) => {
    await client.POST("/notifications/read", { body: ids ? { ids } : {} });
  },
};
