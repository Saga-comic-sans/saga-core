import { commit, db, logAudit, resetDb } from "@/mocks/db";
import { setSlowNetwork } from "@/mocks/latency";
import type { CurrentUser, Db } from "@/mocks/db";
import type { Staff, StaffRole } from "@/mocks/types";
import { respond } from "./util";

export type Settings = Db["settings"];

export function getSettings(): Promise<Settings> {
  return respond(() => db.settings, 200, 400);
}

export function updateSettings(patch: Partial<Settings>): Promise<Settings> {
  return respond(() => {
    Object.assign(db.settings, patch);
    if (patch.offlineMode !== undefined) setSlowNetwork(patch.offlineMode);
    logAudit("changed settings", Object.keys(patch).join(", "));
    commit();
    return db.settings;
  }, 250, 450);
}

export function getMe(): Promise<CurrentUser> {
  return respond(() => db.user, 150, 300);
}

export function updateMe(patch: Partial<Pick<CurrentUser, "name" | "phone" | "email" | "locale" | "title">>): Promise<CurrentUser> {
  return respond(() => {
    Object.assign(db.user, patch);
    const s = db.staff.find((x) => x.id === db.user.id);
    if (s) Object.assign(s, patch);
    commit();
    return db.user;
  }, 250, 450);
}

export function listStaff(): Promise<Staff[]> {
  return respond(() => db.staff);
}

export function inviteStaff(input: { name: string; email: string; role: StaffRole; departmentId: Staff["departmentId"] }): Promise<Staff> {
  return respond(() => {
    const s: Staff = { id: `s-${Date.now()}`, phone: "", shift: "off", lastActiveMin: 99999, ...input };
    db.staff.push(s);
    logAudit("invited", `${s.name} as ${s.role}`);
    commit();
    return s;
  }, 400, 800);
}

export function updateStaff(id: string, patch: Partial<Pick<Staff, "role" | "departmentId" | "admin">>): Promise<Staff> {
  return respond(() => {
    const s = db.staff.find((x) => x.id === id)!;
    Object.assign(s, patch);
    logAudit("changed role of", `${s.name} to ${s.role}`);
    commit();
    return s;
  }, 200, 400);
}

export function removeStaff(id: string): Promise<void> {
  return respond(() => {
    const s = db.staff.find((x) => x.id === id);
    db.staff = db.staff.filter((x) => x.id !== id);
    if (s) logAudit("removed", s.name);
    commit();
  }, 300, 500);
}

export function resetDemoData(): Promise<void> {
  return respond(() => {
    resetDb();
  }, 600, 900);
}
