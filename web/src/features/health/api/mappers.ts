import type { components } from "@/shared/api/schema.gen";
import type { Health } from "../types";

export const toHealth = (wire: components["schemas"]["Health"]): Health => ({ ok: wire.status === "ok", node: wire.node, hospital: wire.hospital });
