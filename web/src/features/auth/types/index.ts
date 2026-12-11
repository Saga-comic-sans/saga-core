import type { components } from "@/shared/api/schema.gen";

export type CurrentUser = components["schemas"]["CurrentUser"];
export type Department = components["schemas"]["Department"];

export interface JoinInput {
  code: string;
  name: string;
  departmentId: string;
  password: string;
}
