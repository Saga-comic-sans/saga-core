import type { components } from "@/shared/api/schema.gen";

type S = components["schemas"];
export type WorkflowWire = S["Workflow"];
export type NetworkRequestWire = S["NetworkRequest"];
export type Danger = S["Danger"];
export type WorkflowStatus = S["WorkflowStatus"];
export type WorkflowField = S["WorkflowField"];
export type FlowNode = S["FlowNode"];
export type FlowKind = FlowNode["kind"];
export type ResourceKind = WorkflowWire["resourceType"];
export type RequestStatus = S["RequestStatus"];
export type Hospital = S["Hospital"];

/** A definition as the UI shows it: targets "all" instead of an empty list. */
export interface Workflow extends Omit<WorkflowWire, "targets"> {
  targets: "all" | string[];
}

/** A request as the UI shows it: the answer's note out of the launch values. */
export interface NetworkRequest extends NetworkRequestWire {
  note?: string;
}

export const WORKFLOWS_TABS = ["workflows", "incoming", "outgoing", "history"] as const;
export type WorkflowsTab = (typeof WORKFLOWS_TABS)[number];

export interface WorkflowsSearch {
  tab?: WorkflowsTab;
  /** Id of the workflow whose launch dialog is open. */
  run?: string;
  /** Hospital id to preselect in the launch dialog. */
  to?: string;
}
