import type { components } from "@/shared/api/schema.gen";

export const toPeerHospitals = (wire: components["schemas"]["Hospital"][]) => wire.filter((h) => h.status !== "local");
