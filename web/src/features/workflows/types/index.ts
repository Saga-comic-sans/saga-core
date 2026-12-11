import type { components } from "@/shared/api/schema.gen";

type S = components["schemas"];
export type Danger = S["Danger"];
export type FlowNode = S["FlowNode"];
export type WorkflowField = S["WorkflowField"];
export type RequestStatus = S["RequestStatus"];
export type NetworkRequest = S["NetworkRequest"];
export type NetworkHospital = S["Hospital"];
export type RunLogEntry = S["RunLogEntry"];
export type WorkflowAction = S["WorkflowAction"];
export type WorkflowScope = S["WorkflowScope"];

/** The builder's view of a workflow: `targets` is "all" or hospital ids, `version` is the published version. */
export interface Workflow extends Omit<S["Workflow"], "targets" | "version" | "publishedVersion"> {
  targets: "all" | string[];
  version: number;
  /** Row version, sent as If-Match on save. */
  rowVersion: number;
}
