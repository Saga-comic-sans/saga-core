import { create } from "zustand";

/**
 * Set when the node answers 403 `second_factor_required` (main.tsx watches every query and mutation);
 * the auth feature's SecondFactorDialog reads it and asks for the code.
 */
export const useSecondFactorStore = create<{ isRequired: boolean; setRequired: (isRequired: boolean) => void }>((set) => ({
  isRequired: false,
  setRequired: (isRequired) => set({ isRequired }),
}));
