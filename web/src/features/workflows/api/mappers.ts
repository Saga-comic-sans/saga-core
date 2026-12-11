import type { NetworkRequest, NetworkRequestWire, Workflow, WorkflowWire } from "../types";

/** The node puts the answer's note under this launch value. */
const NOTE_KEY = "response";

export const toWorkflow = (w: WorkflowWire): Workflow => ({ ...w, targets: w.targets.length === 0 ? "all" : w.targets });

export const toWorkflowWire = (w: Workflow): WorkflowWire => ({ ...w, targets: w.targets === "all" ? [] : w.targets });

export const toWorkflows = (rows: WorkflowWire[]): Workflow[] =>
  rows.map(toWorkflow).sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));

export function toRequest(r: NetworkRequestWire): NetworkRequest {
  const { [NOTE_KEY]: note, ...values } = r.values;
  return { ...r, values, ...(note ? { note } : {}) };
}

export const toRequests = (rows: NetworkRequestWire[]): NetworkRequest[] => rows.map(toRequest);
