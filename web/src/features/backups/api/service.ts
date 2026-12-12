import { client } from "@/shared/api/client";

export const backupsService = {
  overview: async () => (await client.GET("/backups")).data!,
};
