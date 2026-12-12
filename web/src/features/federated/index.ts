// Public API of the federated feature. api/service.ts and api/mappers.ts stay internal.
export * from "./components";
export { federatedKeys } from "./api/keys";
export { federatedListOptions, federatedOverviewOptions, federatedSessionOptions, useFederatedSession, useFederatedSessions } from "./api/queries";
export { trainingLayer, type TrainingLayer, type TrainingState } from "./lib/training-layer";
export type { Session, SessionDetail } from "./types";
