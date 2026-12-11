import { client } from "@/shared/api/client";
import type { AlertAction, AlertState } from "../types";

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
// The client's error middleware throws ApiError on non-2xx, so `data` is set on return.
export const surveillanceService = {
  alerts: async (state: AlertState) => (await client.GET("/surveillance/alerts", { params: { query: { state } } })).data!,
  signals: async () => (await client.GET("/surveillance/signals")).data!,
  scan: async () => (await client.POST("/surveillance/scan")).data!,
  setStatus: async (id: string, version: number, status: AlertAction) =>
    (await client.PATCH("/surveillance/alerts/{id}", { params: { path: { id }, header: { "If-Match": version } }, body: { status } })).data!,
};
