import type { SessionDetail } from "../types";

export type TrainingState = "coordinator" | "sent" | "waiting";

/** What the network map draws for one training: each hospital's state in the current round. */
export interface TrainingLayer {
  sessionId: string;
  title: string;
  coordinatorNode: string;
  round: number;
  rounds: number;
  /** node id → state; the coordinator aggregates, the others send an update per round. */
  nodes: Record<string, TrainingState>;
}

export function trainingLayer(d: SessionDetail): TrainingLayer {
  const { session } = d;
  const sent = new Set(d.updates.filter((u) => u.round === session.currentRound).map((u) => u.node));
  const nodes: Record<string, TrainingState> = { [session.coordinatorNode]: "coordinator" };
  for (const p of d.participants) {
    if (p.node === session.coordinatorNode) continue;
    // The coordinator holds the updates; on a participant, its own last round tells whether it sent.
    nodes[p.node] = sent.has(p.node) || p.lastRound >= session.currentRound ? "sent" : "waiting";
  }
  return { sessionId: session.id, title: session.title, coordinatorNode: session.coordinatorNode, round: session.currentRound, rounds: session.rounds, nodes };
}
