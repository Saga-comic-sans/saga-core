import type { components } from "@/shared/api/schema.gen";

// Schema type -> UI type.

/** Hospitals a record can be shared with: every peer, not this node. */
export const toPeerHospitals = (wire: components["schemas"]["Hospital"][]) => wire.filter((h) => h.status !== "local");
