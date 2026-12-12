import { useReducer } from "react";
import { byId, HOME } from "../lib/demo-network";

/** The request lifecycle the demo shows: sent → (queued in the outbox while the link is down) → delivered → accepted. */
export type DemoPhase = "idle" | "sending" | "queued" | "accepted";

export interface DemoState {
  selected: string;
  /** Peers whose link the visitor cut. Offline nodes are down regardless. */
  cut: string[];
  phase: DemoPhase;
  target: string | null;
  /** The current delivery left from the outbox after an outage. */
  isFromOutbox: boolean;
}

type Action =
  | { type: "select"; id: string }
  | { type: "toggleLink"; id: string }
  | { type: "send" }
  | { type: "arrive" }
  | { type: "reset" };

export const isLinkDown = (s: Pick<DemoState, "cut">, id: string): boolean => s.cut.includes(id) || byId(id).status === "offline";

const initial: DemoState = { selected: "oran", cut: [], phase: "idle", target: null, isFromOutbox: false };

function reduce(s: DemoState, a: Action): DemoState {
  switch (a.type) {
    case "select":
      // A finished request clears when the visitor moves on; one waiting in the outbox stays.
      return s.phase === "accepted" ? { ...s, selected: a.id, phase: "idle", target: null, isFromOutbox: false } : { ...s, selected: a.id };
    case "toggleLink": {
      const cut = s.cut.includes(a.id) ? s.cut.filter((c) => c !== a.id) : [...s.cut, a.id];
      const next = { ...s, cut };
      // The outbox flushes the moment the target's link comes back.
      if (s.phase === "queued" && s.target === a.id && !isLinkDown(next, a.id)) return { ...next, phase: "sending", isFromOutbox: true };
      return next;
    }
    case "send": {
      if (s.selected === HOME.id || s.phase === "sending" || s.phase === "queued") return s;
      const isDown = isLinkDown(s, s.selected);
      return { ...s, target: s.selected, phase: isDown ? "queued" : "sending", isFromOutbox: false };
    }
    case "arrive":
      return s.phase === "sending" ? { ...s, phase: "accepted" } : s;
    case "reset":
      return { ...s, phase: "idle", target: null, isFromOutbox: false, cut: [] };
    default: {
      const never: never = a;
      return never;
    }
  }
}

/** Index of the active step in the four-step strip, or -1 before the first request. */
export function stepOf(s: DemoState): number {
  if (s.phase === "sending") return s.isFromOutbox ? 2 : 0;
  if (s.phase === "queued") return 1;
  if (s.phase === "accepted") return 3;
  return -1;
}

export function useRequestDemo(): [DemoState, (a: Action) => void] {
  return useReducer(reduce, initial);
}
