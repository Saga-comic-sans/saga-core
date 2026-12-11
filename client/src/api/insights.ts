import { commit, db } from "@/mocks/db";
import { analyticsFor, type Analytics } from "@/mocks/seed/insights";
import type { AuditEntry, DepartmentId, Notification } from "@/mocks/types";
import { respond } from "./util";

export type { Analytics };

export function getAnalytics(dept: DepartmentId): Promise<Analytics> {
  return respond(() => analyticsFor(dept), 500, 1000);
}

export function listNotifications(): Promise<Notification[]> {
  return respond(() => db.notifications, 200, 400);
}

export function markNotificationsRead(ids?: string[]): Promise<void> {
  return respond(() => {
    for (const n of db.notifications) if (!ids || ids.includes(n.id)) n.read = true;
    commit();
  }, 100, 200);
}

export function listAudit(): Promise<AuditEntry[]> {
  return respond(() => db.audit, 300, 600);
}
