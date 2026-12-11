import { create } from "zustand";

/** State of the live-update stream (GET /api/v1/events). Offline is a state, not an error. */
export type LiveStatus = "connecting" | "live" | "offline";

export const useLiveStatus = create<{ status: LiveStatus; setStatus: (s: LiveStatus) => void }>()((set) => ({
  status: "connecting",
  setStatus: (status) => set({ status }),
}));
