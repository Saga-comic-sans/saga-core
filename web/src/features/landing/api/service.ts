import type { Landing } from "../types";

// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).
// Placeholder until the typed client and the generated schema land: take the types from
// "@/shared/api/schema.gen.ts" and call "@/shared/api/client" here.
export const landingService = {
  list: (): Promise<Landing[]> => Promise.resolve([]),
};
