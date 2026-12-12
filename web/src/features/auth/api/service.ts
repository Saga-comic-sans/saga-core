import { client } from "@/shared/api/client";
import type { JoinInput } from "../types";

export const authService = {
  identity: async () => (await client.GET("/healthz")).data!,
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
  demoSecondFactorCode: async () => (await client.GET("/dev/second-factor")).data!,
};
