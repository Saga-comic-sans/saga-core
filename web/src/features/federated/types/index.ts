import type { components } from "@/shared/api/schema.gen";

type S = components["schemas"];
export type ModelKind = S["FederatedModelKind"];
export type Protocol = S["FederatedSession"]["protocol"];
export type SessionStatus = S["FederatedSession"]["status"];
export type FailureReason = NonNullable<S["FederatedSession"]["failureReason"]>;
export type JobCommand = S["FederatedJob"]["command"];
export type JobStatus = S["FederatedJob"]["status"];

/** The Python trainer as this node last saw it. */
export interface Trainer {
  available: boolean;
  version: string;
  error?: string;
  checkedAt?: string;
}

/** A hospital that can train a model kind for a task (its own broadcast). */
export interface Capability {
  /** hospital + task + model kind, unique in the overview. */
  key: string;
  hospitalId: string;
  node: string;
  hospital: string;
  isSelf: boolean;
  task: string;
  modelKind: ModelKind;
  trainerVersion: string;
  samples: number;
  publishedAt: string;
}

export interface Overview {
  trainer: Trainer;
  capabilities: Capability[];
}

/** This hospital alone against the federated model, AUC from 0 to 1. */
export interface Comparison {
  aloneHoldoutAuc?: number;
  aloneTestAuc?: number;
  federatedHoldoutAuc?: number;
  federatedTestAuc?: number;
  /** Own patients scored with the final model. */
  predicted: number;
  error?: string;
  /** Completed, but the final model has not scored this hospital's patients yet. */
  isScoring: boolean;
}

export interface Session {
  id: string;
  title: string;
  coordinator: string;
  coordinatorNode: string;
  isOwn: boolean;
  task: string;
  modelKind: ModelKind;
  protocol: Protocol;
  rounds: number;
  currentRound: number;
  roundDeadline?: string;
  status: SessionStatus;
  failureReason?: FailureReason;
  trainerVersion: string;
  comparison: Comparison;
  /** Only the coordinator cancels, and only while training. */
  canCancel: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface Participant {
  hospitalId: string;
  node: string;
  hospital: string;
  isSelf: boolean;
  samples?: number;
  lastRound: number;
}

export interface RoundModel {
  id: string;
  round: number;
  isFinal: boolean;
  holdoutAuc?: number;
  createdAt: string;
}

/** A hospital's update for the current round, held by the coordinator. */
export interface RoundUpdate {
  node: string;
  round: number;
  samples: number;
  receivedAt: string;
}

export interface TrainerJob {
  id: string;
  command: JobCommand;
  status: JobStatus;
  exitCode?: number;
  logTail: string;
  error: string;
  startedAt: string;
  finishedAt?: string;
  /** Wall time when finished. */
  durationMs?: number;
}

export interface SessionDetail {
  session: Session;
  participants: Participant[];
  /** Oldest round first. */
  models: RoundModel[];
  updates: RoundUpdate[];
  /** Newest first. */
  jobs: TrainerJob[];
}
