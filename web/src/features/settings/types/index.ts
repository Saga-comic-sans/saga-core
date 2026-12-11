import type { components } from "@/shared/api/schema.gen";

type S = components["schemas"];
export type Settings = S["Settings"];
export type SettingsPatch = S["SettingsPatch"];
export type CurrentUser = S["CurrentUser"];
export type MePatch = S["MePatch"];
export type Staff = S["Staff"];
export type StaffPatch = S["StaffPatch"];
export type InviteInput = S["InviteRequest"];
export type InviteResult = S["InviteResult"];
export type Department = S["Department"];
export type Role = S["Role"];
export type Hospital = S["Hospital"];
export type AuditEntry = S["AuditEntry"];
export type AuditVerify = S["AuditVerify"];
export type Session = S["Session"];

export interface AuditPage {
  rows: AuditEntry[];
  total: number;
  pageCount: number;
}

/** Settings tabs; the URL keeps the open one (`?tab=`). */
export const SETTINGS_TABS = ["profile", "notifications", "appearance", "security", "members", "node", "sync", "audit"] as const;
export type SettingsTab = (typeof SETTINGS_TABS)[number];

export interface SettingsSearch {
  tab?: SettingsTab;
  page?: number;
}
