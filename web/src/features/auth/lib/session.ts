import { isApiError } from "@/shared/api/errors";

/** True when the node says there is no valid session (route guards use it). */
export const isUnauthenticated = (e: unknown) => isApiError(e, 401);
