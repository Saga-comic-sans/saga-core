import { client, provisioner } from "@/shared/api/client";
import type { DepartmentInput, InviteInput, RoleInput, SetupInput } from "../types";

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
export interface ProvisionJob {
  id: string;
  hospital: string;
  city: string;
  status: "provisioning" | "ready" | "failed" | "removed";
  step: "queued" | "certificates" | "starting" | "ready";
  error?: string;
  webUrl: string;
}

export const onboardingService = {
  provision: (hospital: string, city: string) => provisioner<ProvisionJob>("/nodes", { method: "POST", body: JSON.stringify({ hospital, city }) }),
  provisionStatus: (id: string) => provisioner<ProvisionJob>(`/nodes/${encodeURIComponent(id)}`),
  provisionedNodes: () => provisioner<ProvisionJob[]>("/nodes"),
  removeNode: (id: string) => provisioner<ProvisionJob>(`/nodes/${encodeURIComponent(id)}`, { method: "DELETE" }),

  status: async () => (await client.GET("/setup")).data!,
  setup: async (body: SetupInput) => (await client.POST("/setup", { body })).data!,

  departments: async () => (await client.GET("/departments")).data!,
  createDepartment: async (body: DepartmentInput) => (await client.POST("/departments", { body })).data!,

  roles: async () => (await client.GET("/roles")).data!,
  createRole: async (body: RoleInput) => (await client.POST("/roles", { body })).data!,
  updateRole: async (id: string, body: Partial<RoleInput>) => (await client.PATCH("/roles/{id}", { params: { path: { id } }, body })).data!,
  deleteRole: async (id: string) => {
    await client.DELETE("/roles/{id}", { params: { path: { id } } });
  },

  staff: async () => (await client.GET("/staff")).data!,
  invite: async (body: InviteInput) => (await client.POST("/staff/invites", { body })).data!,
};
