import { isApiError } from "@/shared/api/errors";

export const isUnauthenticated = (e: unknown) => isApiError(e, 401);
