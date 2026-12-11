import { create } from "zustand";
import { persist } from "zustand/middleware";
import type { DepartmentId } from "@/mocks/types";

/** The department the user is working in. Every page scopes its data to it. */
export const useDepartment = create<{ dept: DepartmentId; setDept: (d: DepartmentId) => void }>()(
  persist((set) => ({ dept: "cardiology", setDept: (dept) => set({ dept }) }), { name: "saga.department" }),
);

export type ThemePref = "light" | "dark" | "system";

export const useTheme = create<{ theme: ThemePref; setTheme: (t: ThemePref) => void }>()(
  persist((set) => ({ theme: "light", setTheme: (theme) => set({ theme }) }), { name: "saga.theme" }),
);

export function applyTheme(pref: ThemePref) {
  const dark = pref === "dark" || (pref === "system" && window.matchMedia("(prefers-color-scheme: dark)").matches);
  document.documentElement.classList.toggle("dark", dark);
  document.querySelector('meta[name="theme-color"]')?.setAttribute("content", dark ? "#16181F" : "#FFFFFF");
}

export const usePalette = create<{ open: boolean; setOpen: (o: boolean) => void }>((set) => ({ open: false, setOpen: (open) => set({ open }) }));
