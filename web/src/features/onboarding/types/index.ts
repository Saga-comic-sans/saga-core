import type { components } from "@/shared/api/schema.gen";

type S = components["schemas"];

export type Department = S["Department"];
export type Role = S["Role"];
export type Permission = S["Permission"];
export type Staff = S["Staff"];
export type SetupInput = S["SetupRequest"];
export type DepartmentInput = S["DepartmentInput"];
export type RoleInput = S["RoleInput"];
export type InviteInput = S["InviteRequest"];
