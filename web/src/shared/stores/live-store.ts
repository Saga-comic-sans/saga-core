import { create } from "zustand";

export type LiveStatus = "connecting" | "live" | "offline";

export const useLiveStatus = create<{ status: LiveStatus; setStatus: (s: LiveStatus) => void }>()((set) => ({
  status: "connecting",
  setStatus: (status) => set({ status }),
}));
