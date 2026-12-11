// Public API of the auth feature. api/service.ts and api/mappers.ts stay internal.
export * from "./components";
export { authKeys } from "./api/keys";
export { meQueryOptions, useMe, departmentsQueryOptions, useDepartments } from "./api/queries";
export { useSignIn, useSignOut, useJoin } from "./api/mutations";
export type { CurrentUser, Department } from "./types";
export { isUnauthenticated } from "./lib/session";
