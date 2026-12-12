import { create } from "zustand";

interface DepartmentSummary {
  id: string;
  name: string;
  closed?: boolean;
  closedReason?: string;
}

/** Department names and closures from the node (GET /departments), filled by the app shell. */
export const useDepartmentNames = create<{ names: Record<string, string>; closed: Record<string, string>; set: (list: DepartmentSummary[]) => void }>()((set) => ({
  names: {},
  closed: {},
  set: (list) =>
    set({
      names: Object.fromEntries(list.map((d) => [d.id, d.name])),
      closed: Object.fromEntries(list.filter((d) => d.closed).map((d) => [d.id, d.closedReason ?? ""])),
    }),
}));
