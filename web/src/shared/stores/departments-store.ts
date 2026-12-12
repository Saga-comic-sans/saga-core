import { create } from "zustand";

/** Department names from the node (GET /departments), filled by the app shell. */
export const useDepartmentNames = create<{ names: Record<string, string>; set: (list: { id: string; name: string }[]) => void }>()((set) => ({
  names: {},
  set: (list) => set({ names: Object.fromEntries(list.map((d) => [d.id, d.name])) }),
}));
