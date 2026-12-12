import { skipToken, useQuery } from "@tanstack/react-query";
import { sharedKeys } from "@/shared/api/keys";
import type { components } from "@/shared/api/schema.gen";

type Me = components["schemas"]["CurrentUser"];
type Permission = components["schemas"]["Permission"];
const RANK: Record<Permission["scope"], number> = { department: 1, hospital: 2, network: 3 };

/** Any department but the member's: the check then needs hospital scope. */
export const WHOLE_HOSPITAL = "";

/**
 * can mirrors the server check (domain.Actor.Can): department scope covers the member's own department, hospital
 * scope every department, network scope other hospitals too. The UI hides what this refuses; the server still decides.
 */
export function can(me: Me | undefined, action: Permission["action"], object: Permission["objectType"], dept?: string, network = false) {
  if (!me) return false;
  const need = network ? 3 : dept !== undefined && dept !== me.departmentId ? 2 : 1;
  return me.permissions.some((p) => p.action === action && p.objectType === object && RANK[p.scope] >= need);
}

/** useCan reads the signed-in member from the cache the auth feature fills; it never fetches. */
export function useCan() {
  const { data: me } = useQuery<Me>({ queryKey: sharedKeys.me, queryFn: skipToken });
  return (action: Permission["action"], object: Permission["objectType"], dept?: string, network = false) => can(me, action, object, dept, network);
}
