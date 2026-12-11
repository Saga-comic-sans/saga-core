import { analyticsFor, type Analytics } from "@/mocks/seed/insights";
import type { DepartmentId } from "@/mocks/types";
import { respond } from "./util";

export type { Analytics };

export function getAnalytics(dept: DepartmentId): Promise<Analytics> {
  return respond(() => analyticsFor(dept), 500, 1000);
}
