import { create } from "zustand";

export const useSecondFactorStore = create<{ isRequired: boolean; setRequired: (isRequired: boolean) => void }>((set) => ({
  isRequired: false,
  setRequired: (isRequired) => set({ isRequired }),
}));
