import { client } from "@/shared/api/client";
import type { JoinInput } from "../types";

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
// The client's error middleware throws ApiError on non-2xx, so `data` is set on return.
export const authService = {
  me: async () => (await client.GET("/me")).data!,
  signIn: async (email: string, password: string) => (await client.POST("/auth/sign-in", { body: { email, password } })).data!,
  signOut: async () => {
    await client.POST("/auth/sign-out");
  },
  join: async (body: JoinInput) => (await client.POST("/auth/join", { body })).data!,
  departments: async () => (await client.GET("/departments")).data!,
  verifySecondFactor: async (code: string) => {
    await client.POST("/auth/second-factor", { body: { code } });
  },
  /** Demo nodes only (SAGA_DEMO=1): the current code of the member's demo factor; 404 elsewhere. */
  demoSecondFactorCode: async () => (await client.GET("/dev/second-factor")).data!,
};
