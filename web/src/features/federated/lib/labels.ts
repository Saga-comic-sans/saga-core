import type { StatusTone } from "@/components/ui/badges";
import type { MessageKey } from "@/i18n";
import type { Capability, FailureReason, JobStatus, ModelKind, Protocol, SessionStatus } from "../types";

export const MODEL_KIND_LABEL: Record<ModelKind, MessageKey> = {
  mlp: "federated.modelKind.mlp",
  random_forest: "federated.modelKind.random_forest",
};

export const PROTOCOL_LABEL: Record<Protocol, MessageKey> = {
  fedavg: "federated.protocol.fedavg",
  ensemble_merge: "federated.protocol.ensemble_merge",
};

/** Training needs attention (Ink), a finished model is healthy (green), a failure is not clinical: Slate. */
export const STATUS: Record<SessionStatus, { label: MessageKey; tone: StatusTone }> = {
  training: { label: "federated.status.training", tone: "attention" },
  completed: { label: "federated.status.completed", tone: "good" },
  failed: { label: "federated.status.failed", tone: "neutral" },
};

export const FAILURE_LABEL: Record<FailureReason, MessageKey> = {
  not_enough_participants: "federated.failure.not_enough_participants",
  not_enough_updates: "federated.failure.not_enough_updates",
  cancelled: "federated.failure.cancelled",
  trainer_error: "federated.failure.trainer_error",
};

export const JOB_STATUS: Record<JobStatus, { label: MessageKey; tone: StatusTone }> = {
  running: { label: "federated.job.running", tone: "attention" },
  ok: { label: "federated.job.ok", tone: "good" },
  failed: { label: "federated.job.failed", tone: "neutral" },
  timeout: { label: "federated.job.timeout", tone: "neutral" },
};

/** An AUC (0 to 1) as a percentage with one decimal, e.g. "81.2 %". */
export const aucPercent = (auc: number): string => `${(auc * 100).toFixed(1)} %`;

/** A duration as "850 ms", "12.4 s" or "3 min 05 s". */
export function duration(ms: number): string {
  if (ms < 1000) return `${Math.round(ms)} ms`;
  const s = ms / 1000;
  if (s < 60) return `${s.toFixed(1)} s`;
  const whole = Math.round(s);
  return `${Math.floor(whole / 60)} min ${String(whole % 60).padStart(2, "0")} s`;
}

/** The capabilities that can train `task`, one per hospital (the largest sample count wins). */
export function capableHospitals(capabilities: Capability[], task: string): Capability[] {
  const best = new Map<string, Capability>();
  for (const c of capabilities) {
    if (c.task !== task) continue;
    const seen = best.get(c.hospitalId);
    if (!seen || c.samples > seen.samples) best.set(c.hospitalId, c);
  }
  return [...best.values()];
}
