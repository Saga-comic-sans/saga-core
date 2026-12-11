import { client } from "@/shared/api/client";

export const notificationsService = {
  list: async () => (await client.GET("/notifications")).data!,
  markRead: async (ids?: string[]) => {
    await client.POST("/notifications/read", { body: ids ? { ids } : {} });
  },
};
