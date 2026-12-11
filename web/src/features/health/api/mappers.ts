import type { components } from "@/shared/api/schema.gen";
import type { Health } from "../types";

// Schema type -> UI type.
export const toHealth = (wire: components["schemas"]["Health"]): Health => ({ ok: wire.status === "ok" });
