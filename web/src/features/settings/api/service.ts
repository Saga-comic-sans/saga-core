import { client } from "@/shared/api/client";
import type { InviteInput, MePatch, SettingsPatch, StaffPatch } from "../types";

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
// The client's error middleware throws ApiError on non-2xx, so `data` is set on return.
export const settingsService = {
  get: async () => (await client.GET("/settings")).data!,
  update: async (body: SettingsPatch) => (await client.PATCH("/settings", { body })).data!,

  me: async () => (await client.GET("/me")).data!,
  updateMe: async (body: MePatch) => (await client.PATCH("/me", { body })).data!,
  changePassword: async (body: { current: string; next: string }) => {
    await client.PUT("/me/password", { body });
  },
  sessions: async () => (await client.GET("/me/sessions")).data!,
  revokeSession: async (id: string) => {
    await client.DELETE("/me/sessions/{id}", { params: { path: { id } } });
  },

  departments: async () => (await client.GET("/departments")).data!,
  roles: async () => (await client.GET("/roles")).data!,
  staff: async () => (await client.GET("/staff")).data!,
  invite: async (body: InviteInput) => (await client.POST("/staff/invites", { body })).data!,
  updateStaff: async (id: string, body: StaffPatch) => (await client.PATCH("/staff/{id}", { params: { path: { id } }, body })).data!,
  removeStaff: async (id: string) => {
    await client.DELETE("/staff/{id}", { params: { path: { id } } });
  },

  hospitals: async () => (await client.GET("/hospitals")).data!,
  audit: async (page: number, pageSize: number) => (await client.GET("/audit", { params: { query: { page, pageSize } } })).data!,
  verifyAudit: async () => (await client.GET("/audit/verify")).data!,
  resetDemoData: async () => {
    await client.POST("/dev/reset");
  },
};
