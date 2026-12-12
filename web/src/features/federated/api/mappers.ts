import type { components } from "@/shared/api/schema.gen";
import type { Capability, Comparison, Overview, Participant, RoundModel, RoundUpdate, Session, SessionDetail, TrainerJob } from "../types";

type S = components["schemas"];

export const toCapability = ({ self, ...c }: S["FederatedCapability"]): Capability => ({
  ...c,
  key: `${c.hospitalId}:${c.task}:${c.modelKind}`,
  isSelf: self,
});

export const toOverview = ({ trainer, capabilities }: S["FederatedOverview"]): Overview => ({
  trainer: { available: trainer.available, version: trainer.version, error: trainer.error, checkedAt: trainer.checkedAt },
  // This hospital first, then by name, so the table reads the same on every refresh.
  capabilities: capabilities.map(toCapability).sort((a, b) => Number(b.isSelf) - Number(a.isSelf) || a.hospital.localeCompare(b.hospital) || a.modelKind.localeCompare(b.modelKind)),
});

const toComparison = (c: S["FederatedComparison"], status: Session["status"]): Comparison => ({
  ...c,
  isScoring: status === "completed" && c.predicted === 0 && !c.error,
});

export const toSession = ({ own, comparison, ...s }: S["FederatedSession"]): Session => ({
  ...s,
  isOwn: own,
  comparison: toComparison(comparison, s.status),
  canCancel: own && s.status === "training",
});

const toParticipant = ({ self, ...p }: S["FederatedParticipant"]): Participant => ({ ...p, isSelf: self });

const toRoundModel = ({ id, round, final, holdoutAuc, createdAt }: S["FederatedRoundModel"]): RoundModel => ({ id, round, isFinal: final, holdoutAuc, createdAt });

const toUpdate = ({ node, round, samples, receivedAt }: S["FederatedUpdate"]): RoundUpdate => ({ node, round, samples, receivedAt });

export const toJob = (j: S["FederatedJob"]): TrainerJob => ({
  ...j,
  durationMs: j.finishedAt ? Math.max(0, new Date(j.finishedAt).getTime() - new Date(j.startedAt).getTime()) : undefined,
});

export const toSessionDetail = (wire: S["FederatedSessionDetail"]): SessionDetail => ({
  session: toSession(wire.session),
  participants: wire.participants.map(toParticipant).sort((a, b) => Number(b.isSelf) - Number(a.isSelf) || a.hospital.localeCompare(b.hospital)),
  models: wire.models.map(toRoundModel).sort((a, b) => a.round - b.round || Number(a.isFinal) - Number(b.isFinal)),
  updates: wire.updates.map(toUpdate),
  jobs: wire.jobs.map(toJob).sort((a, b) => b.startedAt.localeCompare(a.startedAt)),
});

/** The node still changes this session: a round is running, or the final model is scoring patients. */
export const isSessionLive = (s: Pick<Session, "status" | "comparison">): boolean => s.status === "training" || s.comparison.isScoring;
