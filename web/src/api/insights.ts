import { commit, db } from "@/mocks/db";
import type { Notification } from "@/mocks/types";
import { respond } from "./util";

export function listNotifications(): Promise<Notification[]> {
  return respond(() => db.notifications, 200, 400);
}

export function markNotificationsRead(ids?: string[]): Promise<void> {
  return respond(() => {
    for (const n of db.notifications) if (!ids || ids.includes(n.id)) n.read = true;
    commit();
  }, 100, 200);
}

