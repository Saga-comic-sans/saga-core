import type { components } from "@/shared/api/schema.gen";
import type { AuditPage } from "../types";

export const AUDIT_PAGE_SIZE = 20;

// Schema type -> UI type.
export const toAuditPage = (wire: components["schemas"]["AuditPage"]): AuditPage => ({
  ...wire,
  pageCount: Math.max(1, Math.ceil(wire.total / AUDIT_PAGE_SIZE)),
});

/** Role names for the role pickers; staff carry their role by name. */
export const toRoleNames = (wire: components["schemas"]["Role"][]) => wire.map((r) => r.name);
