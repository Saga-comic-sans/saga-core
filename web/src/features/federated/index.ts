// Public API of the federated feature. api/service.ts and api/mappers.ts stay internal.
export * from "./components";
export { federatedKeys } from "./api/keys";
export { federatedListOptions, useFederatedList } from "./api/queries";
export type { Federated } from "./types";
