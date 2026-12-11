import type { AlertState } from "../types";

export const surveillanceKeys = {
  all: ["surveillance"] as const,
  alerts: (state: AlertState) => [...surveillanceKeys.all, "alerts", state] as const,
  signals: () => [...surveillanceKeys.all, "signals"] as const,
};
